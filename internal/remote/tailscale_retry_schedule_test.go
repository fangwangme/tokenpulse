package remote

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestTailscaleRetryScheduleAndExhaustion(t *testing.T) {
	wantDelays := []time.Duration{
		2 * time.Second,
		5 * time.Second,
		15 * time.Second,
		30 * time.Second,
		60 * time.Second,
	}
	if !reflect.DeepEqual(tailscaleRetryDelays, wantDelays) {
		t.Fatalf("tailscaleRetryDelays = %v, want %v", tailscaleRetryDelays, wantDelays)
	}

	var calls atomic.Int32
	srv := &Server{
		DataDir: t.TempDir(),
		Options: Options{Port: 14120, HTTPSPort: 18444},
		Access: Access{
			Mode:     "local",
			BindHost: "127.0.0.1",
			URL:      "http://localhost:14120/",
			Hosts:    map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true},
		},
		stop: make(chan struct{}),
		retryDelays: []time.Duration{
			5 * time.Millisecond,
			5 * time.Millisecond,
			5 * time.Millisecond,
			5 * time.Millisecond,
			5 * time.Millisecond,
		},
		probeAccess: func(ctx context.Context, port, httpsPort int, noTailscale, lan bool) Access {
			calls.Add(1)
			return Access{
				Mode:     "local",
				BindHost: "127.0.0.1",
				URL:      "http://localhost:14120/",
				Hosts:    map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true},
			}
		},
	}

	srv.retryTailscaleStartup(context.Background())

	if got := calls.Load(); got != 5 {
		t.Fatalf("retry attempts = %d, want 5", got)
	}
	if got := srv.currentAccess().Mode; got != "local" {
		t.Fatalf("access mode after exhaustion = %q, want local", got)
	}
}

func TestShouldRetryTailscaleStartupFlags(t *testing.T) {
	local := Access{Mode: "local"}
	if !shouldRetryTailscaleStartup(local, Options{}) {
		t.Fatal("default local startup should retry Tailscale")
	}
	if shouldRetryTailscaleStartup(local, Options{NoTailscale: true}) {
		t.Fatal("--no-tailscale should not retry Tailscale")
	}
	if shouldRetryTailscaleStartup(local, Options{LAN: true}) {
		t.Fatal("--lan should not retry Tailscale")
	}
	if shouldRetryTailscaleStartup(Access{Mode: "tailscale-serve"}, Options{}) {
		t.Fatal("tailscale-serve startup should not retry")
	}
	if shouldRetryTailscaleStartup(Access{Mode: "tailscale-ip"}, Options{}) {
		t.Fatal("tailscale-ip startup should not retry")
	}
}

func TestTailscaleRetryContinuesAfterTransientServeConfigureFailure(t *testing.T) {
	port := 14120
	httpsPort := 18447
	bgCallsFile := filepath.Join(t.TempDir(), "bg-calls")

	script := fmt.Sprintf(`
if [ "$1" = "status" ] && [ "$2" = "--json" ]; then
  printf '{"BackendState":"Running","Self":{"DNSName":"box.tail.ts.net.","TailscaleIPs":["100.64.0.1"]}}'
  exit 0
fi
if [ "$1" = "serve" ] && [ "$2" = "status" ] && [ "$3" = "--json" ]; then
  printf '{}'
  exit 0
fi
if [ "$1" = "serve" ] && [ "$2" = "--bg" ]; then
  count=0
  if [ -f %s ]; then count=$(cat %s); fi
  count=$((count + 1))
  printf '%%s' "$count" > %s
  if [ "$count" -eq 1 ]; then
    exit 1
  fi
  exit 0
fi
exit 1
`, strconv.Quote(bgCallsFile), strconv.Quote(bgCallsFile), strconv.Quote(bgCallsFile))
	writeFakeTailscale(t, script)

	dir := t.TempDir()
	srv := &Server{
		DataDir: dir,
		Options: Options{Port: port, HTTPSPort: httpsPort},
		Access: Access{
			Mode:     "local",
			BindHost: "127.0.0.1",
			URL:      fmt.Sprintf("http://localhost:%d/", port),
			Hosts:    map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true},
		},
		stop: make(chan struct{}),
		retryDelays: []time.Duration{
			5 * time.Millisecond,
			5 * time.Millisecond,
			5 * time.Millisecond,
		},
	}

	srv.retryTailscaleStartup(context.Background())

	gotAccess := srv.currentAccess()
	wantURL := fmt.Sprintf("https://box.tail.ts.net:%d/", httpsPort)
	if gotAccess.Mode != "tailscale-serve" || gotAccess.URL != wantURL {
		t.Fatalf("access after transient serve --bg failure = %+v, want tailscale-serve %q", gotAccess, wantURL)
	}
	rawCalls, err := os.ReadFile(bgCallsFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(rawCalls)); got != "2" {
		t.Fatalf("tailscale serve --bg calls = %q, want 2", got)
	}
}

func TestLocalhostSessionSurvivesUpgradeToTailscaleServe(t *testing.T) {
	srv := testServer(t)
	srv.Access = Access{
		Mode:     "local",
		BindHost: "127.0.0.1",
		URL:      "http://localhost:14120/",
		Hosts:    map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true},
	}

	token, err := srv.State.Token()
	if err != nil {
		t.Fatal(err)
	}
	pairReq := httptest.NewRequest(http.MethodPost, "http://localhost:14120/api/pair", strings.NewReader(fmt.Sprintf(`{"token":%q}`, token)))
	pairReq.Host = "localhost:14120"
	pairRec := perform(srv, pairReq)
	if pairRec.Code != http.StatusOK {
		t.Fatalf("local pair = %d %s", pairRec.Code, pairRec.Body.String())
	}
	var cookie *http.Cookie
	for _, c := range pairRec.Result().Cookies() {
		if c.Name == "tokenpulse_session" {
			cookie = c
		}
	}
	if cookie == nil || cookie.Secure {
		t.Fatalf("local session cookie = %+v, want Secure=false", cookie)
	}

	srv.setAccess(Access{
		Mode:     "tailscale-serve",
		BindHost: "127.0.0.1",
		URL:      "https://box.tail.ts.net:18444/",
		HTTPS:    true,
		Hosts: map[string]bool{
			"localhost":       true,
			"127.0.0.1":       true,
			"::1":             true,
			"box.tail.ts.net": true,
		},
	})

	body := `{"display.quota_display_mode":"used"}`
	localPatch := httptest.NewRequest(http.MethodPatch, "http://localhost:14120/api/settings", strings.NewReader(body))
	localPatch.Host = "localhost:14120"
	localPatch.Header.Set("Origin", "http://localhost:14120")
	localPatch.AddCookie(cookie)
	if rec := perform(srv, localPatch); rec.Code != http.StatusOK {
		t.Fatalf("localhost PATCH after upgrade = %d %s, want 200", rec.Code, rec.Body.String())
	}

	tailnetHTTPPatch := httptest.NewRequest(http.MethodPatch, "http://box.tail.ts.net:18444/api/settings", strings.NewReader(body))
	tailnetHTTPPatch.Host = "box.tail.ts.net:18444"
	tailnetHTTPPatch.Header.Set("Origin", "http://box.tail.ts.net:18444")
	tailnetHTTPPatch.AddCookie(cookie)
	if rec := perform(srv, tailnetHTTPPatch); rec.Code != http.StatusForbidden {
		t.Fatalf("tailnet http PATCH after upgrade = %d, want 403", rec.Code)
	}

	tailnetHTTPSPatch := httptest.NewRequest(http.MethodPatch, "https://box.tail.ts.net:18444/api/settings", strings.NewReader(body))
	tailnetHTTPSPatch.Host = "box.tail.ts.net:18444"
	tailnetHTTPSPatch.Header.Set("Origin", "https://box.tail.ts.net:18444")
	tailnetHTTPSPatch.AddCookie(cookie)
	if rec := perform(srv, tailnetHTTPSPatch); rec.Code != http.StatusOK {
		t.Fatalf("tailnet https PATCH after upgrade = %d %s, want 200", rec.Code, rec.Body.String())
	}

	httpServer := httptest.NewServer(srv.rootHandler())
	defer httpServer.Close()
	header := http.Header{}
	header.Set("Origin", httpServer.URL)
	header.Set("Cookie", "tokenpulse_session="+cookie.Value)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(httpServer.URL, "http")+"/ws", header)
	if err != nil {
		t.Fatalf("localhost WS handshake after upgrade failed: %v", err)
	}
	_ = conn.Close()
}
