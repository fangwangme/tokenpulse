package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func stubTailscale(t *testing.T, delays []time.Duration, fn func(ctx context.Context, args ...string) ([]byte, error)) {
	t.Helper()
	prevExec := execTailscale
	prevDelays := tailscaleRetryDelays
	execTailscale = fn
	if delays != nil {
		tailscaleRetryDelays = delays
	}
	t.Cleanup(func() {
		execTailscale = prevExec
		tailscaleRetryDelays = prevDelays
	})
}

func newLocalTestServer(t *testing.T, port, httpsPort int) *Server {
	t.Helper()
	srv := testServer(t)
	srv.Options = Options{Port: port, HTTPSPort: httpsPort}
	srv.Access = Access{
		Mode:     "local",
		BindHost: "127.0.0.1",
		URL:      fmt.Sprintf("http://localhost:%d/", port),
		Hosts:    map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true},
	}
	return srv
}

func TestTailscaleStartupRetryUpgradesInPlaceAndKeepsLocalhostSession(t *testing.T) {
	const (
		port      = 14120
		httpsPort = 18444
	)
	var statusCalls atomic.Int32
	stubTailscale(t, []time.Duration{5 * time.Millisecond, 5 * time.Millisecond, 5 * time.Millisecond}, func(_ context.Context, args ...string) ([]byte, error) {
		if len(args) >= 2 && args[0] == "status" && args[1] == "--json" {
			switch statusCalls.Add(1) {
			case 1:
				return nil, errors.New("tailscaled starting")
			case 2:
				return []byte(`{"BackendState":"Starting","Self":{"DNSName":"box.tail.ts.net.","TailscaleIPs":["100.64.0.1"]}}`), nil
			default:
				return []byte(`{"BackendState":"Running","Self":{"DNSName":"box.tail.ts.net.","TailscaleIPs":["100.64.0.1"]}}`), nil
			}
		}
		if len(args) >= 3 && args[0] == "serve" && args[1] == "status" {
			return fmt.Appendf(nil, `{"Web":{"box.tail.ts.net:%d":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:%d"}}}}}`, httpsPort, port), nil
		}
		return nil, errors.New("unexpected command")
	})

	srv := newLocalTestServer(t, port, httpsPort)
	token, _ := srv.State.Token()

	pairLocal := httptest.NewRequest(http.MethodPost, fmt.Sprintf("http://localhost:%d/api/pair", port), strings.NewReader(fmt.Sprintf(`{"token":%q}`, token)))
	pairLocal.Host = fmt.Sprintf("localhost:%d", port)
	localRec := perform(srv, pairLocal)
	if localRec.Code != http.StatusOK {
		t.Fatalf("local pair = %d", localRec.Code)
	}
	localCookie := localRec.Result().Cookies()[0]

	pre := httptest.NewRequest(http.MethodGet, fmt.Sprintf("http://box.tail.ts.net:%d/", httpsPort), nil)
	pre.Host = fmt.Sprintf("box.tail.ts.net:%d", httpsPort)
	if rec := perform(srv, pre); rec.Code != http.StatusForbidden {
		t.Fatalf("pre-upgrade tailnet status = %d, want 403", rec.Code)
	}

	srv.retryTailscaleStartup(context.Background())

	wantURL := fmt.Sprintf("https://box.tail.ts.net:%d/", httpsPort)
	rawURL, err := os.ReadFile(filepath.Join(srv.DataDir, "serve.url"))
	if err != nil || strings.TrimSpace(string(rawURL)) != wantURL {
		t.Fatalf("serve.url = %q (%v), want %q", strings.TrimSpace(string(rawURL)), err, wantURL)
	}
	if got := srv.Runtime.Status().WebURL; got != wantURL {
		t.Fatalf("Runtime.Status().WebURL = %q, want %q", got, wantURL)
	}
	if rec := perform(srv, pre); rec.Code != http.StatusOK {
		t.Fatalf("post-upgrade tailnet status = %d, want 200", rec.Code)
	}

	pairTailnet := httptest.NewRequest(http.MethodPost, fmt.Sprintf("https://box.tail.ts.net:%d/api/pair", httpsPort), strings.NewReader(fmt.Sprintf(`{"token":%q}`, token)))
	pairTailnet.Host = fmt.Sprintf("box.tail.ts.net:%d", httpsPort)
	tailnetRec := perform(srv, pairTailnet)
	if tailnetRec.Code != http.StatusOK || !tailnetRec.Result().Cookies()[0].Secure {
		t.Fatalf("post-upgrade pair = %d cookies=%+v, want 200 Secure", tailnetRec.Code, tailnetRec.Result().Cookies())
	}

	body := `{"display.quota_display_mode":"used"}`
	localPatch := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("http://localhost:%d/api/settings", port), strings.NewReader(body))
	localPatch.Host = fmt.Sprintf("localhost:%d", port)
	localPatch.Header.Set("Origin", fmt.Sprintf("http://localhost:%d", port))
	localPatch.AddCookie(localCookie)
	if rec := perform(srv, localPatch); rec.Code != http.StatusOK {
		t.Fatalf("localhost PATCH after upgrade = %d, want 200", rec.Code)
	}

	tailnetHTTP := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("http://box.tail.ts.net:%d/api/settings", httpsPort), strings.NewReader(body))
	tailnetHTTP.Host = fmt.Sprintf("box.tail.ts.net:%d", httpsPort)
	tailnetHTTP.Header.Set("Origin", fmt.Sprintf("http://box.tail.ts.net:%d", httpsPort))
	tailnetHTTP.AddCookie(localCookie)
	if rec := perform(srv, tailnetHTTP); rec.Code != http.StatusForbidden {
		t.Fatalf("tailnet http PATCH = %d, want 403", rec.Code)
	}

	wsSrv := httptest.NewServer(srv.rootHandler())
	defer wsSrv.Close()
	header := http.Header{"Origin": {wsSrv.URL}, "Cookie": {"tokenpulse_session=" + localCookie.Value}}
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(wsSrv.URL, "http")+"/ws", header)
	if err != nil {
		t.Fatalf("localhost WS after upgrade failed: %v", err)
	}
	_ = conn.Close()
}

func TestTailscaleStartupRetryConflictAndTransientConfigure(t *testing.T) {
	const (
		port      = 14120
		httpsPort = 18444
	)

	t.Run("stops on foreign serve target", func(t *testing.T) {
		var statusCalls, bgCalls atomic.Int32
		stubTailscale(t, []time.Duration{5 * time.Millisecond, 5 * time.Millisecond}, func(_ context.Context, args ...string) ([]byte, error) {
			if args[0] == "status" {
				statusCalls.Add(1)
				return []byte(`{"BackendState":"Running","Self":{"DNSName":"box.tail.ts.net.","TailscaleIPs":["100.64.0.1"]}}`), nil
			}
			if args[0] == "serve" && args[1] == "status" {
				return fmt.Appendf(nil, `{"Web":{"box.tail.ts.net:%d":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:9999"}}}}}`, httpsPort), nil
			}
			bgCalls.Add(1)
			return nil, nil
		})
		srv := newLocalTestServer(t, port, httpsPort)
		srv.retryTailscaleStartup(context.Background())
		if statusCalls.Load() != 1 || bgCalls.Load() != 0 || srv.currentAccess().Mode != "local" {
			t.Fatalf("statusCalls=%d bgCalls=%d mode=%q, want 1, 0, local", statusCalls.Load(), bgCalls.Load(), srv.currentAccess().Mode)
		}
	})

	t.Run("retries transient serve --bg failure", func(t *testing.T) {
		var bgCalls atomic.Int32
		stubTailscale(t, []time.Duration{5 * time.Millisecond, 5 * time.Millisecond}, func(_ context.Context, args ...string) ([]byte, error) {
			if args[0] == "status" {
				return []byte(`{"BackendState":"Running","Self":{"DNSName":"box.tail.ts.net.","TailscaleIPs":["100.64.0.1"]}}`), nil
			}
			if args[0] == "serve" && args[1] == "status" {
				return []byte(`{}`), nil
			}
			if bgCalls.Add(1) == 1 {
				return nil, errors.New("transient error")
			}
			return nil, nil
		})
		srv := newLocalTestServer(t, port, httpsPort)
		srv.retryTailscaleStartup(context.Background())
		if bgCalls.Load() != 2 || srv.currentAccess().Mode != "tailscale-serve" {
			t.Fatalf("bgCalls=%d mode=%q, want 2, tailscale-serve", bgCalls.Load(), srv.currentAccess().Mode)
		}
	})

	t.Run("does not overwrite serve on status error", func(t *testing.T) {
		var statusCalls, bgCalls atomic.Int32
		stubTailscale(t, []time.Duration{5 * time.Millisecond, 5 * time.Millisecond}, func(_ context.Context, args ...string) ([]byte, error) {
			if args[0] == "status" {
				return []byte(`{"BackendState":"Running","Self":{"DNSName":"box.tail.ts.net.","TailscaleIPs":["100.64.0.1"]}}`), nil
			}
			if args[0] == "serve" && args[1] == "status" {
				if statusCalls.Add(1) == 1 {
					return nil, errors.New("serve status timeout")
				}
				return fmt.Appendf(nil, `{"Web":{"box.tail.ts.net:%d":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:%d"}}}}}`, httpsPort, port), nil
			}
			bgCalls.Add(1)
			return nil, nil
		})
		srv := newLocalTestServer(t, port, httpsPort)
		srv.retryTailscaleStartup(context.Background())
		if bgCalls.Load() != 0 || srv.currentAccess().Mode != "tailscale-serve" {
			t.Fatalf("bgCalls=%d mode=%q, want 0, tailscale-serve", bgCalls.Load(), srv.currentAccess().Mode)
		}
	})
}

func TestTailscaleStartupRetryBudget(t *testing.T) {
	want := []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second, 30 * time.Second, 60 * time.Second}
	if !reflect.DeepEqual(tailscaleRetryDelays, want) {
		t.Fatalf("tailscaleRetryDelays = %v, want %v", tailscaleRetryDelays, want)
	}

	var calls atomic.Int32
	stubTailscale(t, []time.Duration{2 * time.Millisecond, 2 * time.Millisecond, 2 * time.Millisecond, 2 * time.Millisecond, 2 * time.Millisecond}, func(_ context.Context, _ ...string) ([]byte, error) {
		calls.Add(1)
		return nil, errors.New("unavailable")
	})

	srv := newLocalTestServer(t, 14120, 18444)
	srv.retryTailscaleStartup(context.Background())
	if calls.Load() != 5 || srv.currentAccess().Mode != "local" {
		t.Fatalf("calls=%d mode=%q, want 5, local", calls.Load(), srv.currentAccess().Mode)
	}
}
