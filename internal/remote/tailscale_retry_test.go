package remote

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func reservePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return port
}

func writeFakeTailscale(t *testing.T, scriptBody string) (string, string) {
	t.Helper()
	binDir := t.TempDir()
	stateFile := filepath.Join(binDir, "calls")
	script := "#!/bin/sh\n" +
		"STATE_FILE=" + strconv.Quote(stateFile) + "\n" +
		scriptBody + "\n"
	path := filepath.Join(binDir, "tailscale")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return path, stateFile
}

func startRetryTestServer(t *testing.T, port, httpsPort int) (*Server, string, <-chan error) {
	t.Helper()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	cfg := `[display]
refresh_quota = false
auto_refresh_secs = 900
scan_antigravity = false

[providers.claude]
enabled = false

[providers.codex]
enabled = false

[providers.opencode]
enabled = false
`
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", dir)
	t.Setenv("TOKENPULSE_ENV", "test")
	t.Setenv("TOKENPULSE_DATA_DIR", dir)
	t.Setenv("TOKENPULSE_CONFIG_PATH", cfgPath)

	srv, err := NewServer(Options{
		Port:      port,
		HTTPSPort: httpsPort,
		Quiet:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- srv.Run()
	}()

	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	deadline := time.Now().Add(5 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			break
		}
		select {
		case runErr := <-done:
			t.Fatalf("server exited early: %v", runErr)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not start listening on %s", addr)
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Cleanup(func() {
		srv.Shutdown()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	})
	return srv, dir, done
}

func httpGetWithHost(port int, host, path string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d%s", port, path), nil)
	if err != nil {
		return nil, err
	}
	req.Host = host
	client := &http.Client{Timeout: 2 * time.Second}
	return client.Do(req)
}

func TestTailscaleStartupRetryUpgradesInPlace(t *testing.T) {
	port := reservePort(t)
	httpsPort := 18444
	readyFile := filepath.Join(t.TempDir(), "ready")

	script := fmt.Sprintf(`
if [ "$1" = "status" ] && [ "$2" = "--json" ]; then
  if [ ! -f %s ]; then
    exit 1
  fi
  printf '{"BackendState":"Running","Self":{"DNSName":"box.tail.ts.net.","TailscaleIPs":["100.64.0.1"]}}'
  exit 0
fi
if [ "$1" = "serve" ] && [ "$2" = "status" ] && [ "$3" = "--json" ]; then
  printf '{"Web":{"box.tail.ts.net:%d":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:%d"}}}}}'
  exit 0
fi
exit 1
`, strconv.Quote(readyFile), httpsPort, port)
	writeFakeTailscale(t, script)

	srv, dir, _ := startRetryTestServer(t, port, httpsPort)

	resp, err := httpGetWithHost(port, fmt.Sprintf("box.tail.ts.net:%d", httpsPort), "/")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("initial tailscale host status = %d, want 403", resp.StatusCode)
	}

	if err := os.WriteFile(readyFile, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}

	wantURL := fmt.Sprintf("https://box.tail.ts.net:%d/", httpsPort)
	deadline := time.Now().Add(10 * time.Second)
	for {
		r, err := httpGetWithHost(port, fmt.Sprintf("box.tail.ts.net:%d", httpsPort), "/")
		if err == nil {
			code := r.StatusCode
			_ = r.Body.Close()
			if code == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not upgrade to tailscale-serve within deadline; webURL=%q", srv.Runtime.Status().WebURL)
		}
		time.Sleep(100 * time.Millisecond)
	}

	rawURL, err := os.ReadFile(filepath.Join(dir, "serve.url"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(rawURL)); got != wantURL {
		t.Fatalf("serve.url = %q, want %q", got, wantURL)
	}
	if got := srv.Runtime.Status().WebURL; got != wantURL {
		t.Fatalf("Runtime.Status().WebURL = %q, want %q", got, wantURL)
	}

	token, err := srv.State.Token()
	if err != nil {
		t.Fatal(err)
	}
	pairReq, err := http.NewRequest(
		http.MethodPost,
		fmt.Sprintf("http://127.0.0.1:%d/api/pair", port),
		strings.NewReader(fmt.Sprintf(`{"token":%q}`, token)),
	)
	if err != nil {
		t.Fatal(err)
	}
	pairReq.Host = fmt.Sprintf("box.tail.ts.net:%d", httpsPort)
	pairResp, err := (&http.Client{Timeout: 2 * time.Second}).Do(pairReq)
	if err != nil {
		t.Fatal(err)
	}
	defer pairResp.Body.Close()
	if pairResp.StatusCode != http.StatusOK {
		t.Fatalf("pair status = %d, want 200", pairResp.StatusCode)
	}
	var sessionCookie *http.Cookie
	for _, c := range pairResp.Cookies() {
		if c.Name == "tokenpulse_session" {
			sessionCookie = c
		}
	}
	if sessionCookie == nil || !sessionCookie.Secure {
		t.Fatalf("session cookie = %+v, want Secure=true after upgrade", sessionCookie)
	}
}

func TestTailscaleStartupRetryIgnoresNonRunningBackend(t *testing.T) {
	port := reservePort(t)
	httpsPort := 18445
	readyFile := filepath.Join(t.TempDir(), "ready")

	script := fmt.Sprintf(`
if [ "$1" = "status" ] && [ "$2" = "--json" ]; then
  if [ ! -f %s ]; then
    printf '{"BackendState":"Starting","Self":{"DNSName":"box.tail.ts.net.","TailscaleIPs":["100.64.0.1"]}}'
    exit 0
  fi
  printf '{"BackendState":"Running","Self":{"DNSName":"box.tail.ts.net.","TailscaleIPs":["100.64.0.1"]}}'
  exit 0
fi
if [ "$1" = "serve" ] && [ "$2" = "status" ] && [ "$3" = "--json" ]; then
  printf '{"Web":{"box.tail.ts.net:%d":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:%d"}}}}}'
  exit 0
fi
exit 1
`, strconv.Quote(readyFile), httpsPort, port)
	writeFakeTailscale(t, script)

	srv, _, _ := startRetryTestServer(t, port, httpsPort)

	resp, err := httpGetWithHost(port, fmt.Sprintf("box.tail.ts.net:%d", httpsPort), "/")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status while BackendState=Starting was %d, want 403 (local fallback)", resp.StatusCode)
	}

	if err := os.WriteFile(readyFile, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}

	wantURL := fmt.Sprintf("https://box.tail.ts.net:%d/", httpsPort)
	deadline := time.Now().Add(10 * time.Second)
	for {
		if srv.Runtime.Status().WebURL == wantURL {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("did not upgrade once BackendState became Running; webURL=%q", srv.Runtime.Status().WebURL)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestTailscaleStartupRetryStopsOnTailscaleIP(t *testing.T) {
	port := reservePort(t)
	httpsPort := 18446
	bgMarker := filepath.Join(t.TempDir(), "serve-bg-called")

	script := fmt.Sprintf(`
if [ "$1" = "status" ] && [ "$2" = "--json" ]; then
  count=0
  if [ -f "$STATE_FILE" ]; then count=$(cat "$STATE_FILE"); fi
  count=$((count + 1))
  printf '%%s' "$count" > "$STATE_FILE"
  if [ "$count" -eq 1 ]; then
    exit 1
  fi
  printf '{"BackendState":"Running","Self":{"DNSName":"box.tail.ts.net.","TailscaleIPs":["100.64.0.1"]}}'
  exit 0
fi
if [ "$1" = "serve" ] && [ "$2" = "status" ] && [ "$3" = "--json" ]; then
  printf '{"Web":{"box.tail.ts.net:%d":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:9999"}}}}}'
  exit 0
fi
if [ "$1" = "serve" ] && [ "$2" = "--bg" ]; then
  touch %s
  exit 0
fi
exit 1
`, httpsPort, strconv.Quote(bgMarker))
	_, stateFile := writeFakeTailscale(t, script)

	srv, dir, _ := startRetryTestServer(t, port, httpsPort)

	deadline := time.Now().Add(6 * time.Second)
	for {
		raw, err := os.ReadFile(stateFile)
		if err == nil && strings.TrimSpace(string(raw)) != "" && strings.TrimSpace(string(raw)) != "1" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected at least one background retry after local startup; calls=%q", string(raw))
		}
		time.Sleep(100 * time.Millisecond)
	}

	time.Sleep(6 * time.Second)

	rawCalls, err := os.ReadFile(stateFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(rawCalls)); got != "2" {
		t.Fatalf("tailscale status calls = %q, want 2 (stop retrying after tailscale-ip)", got)
	}
	if _, err := os.Stat(bgMarker); err == nil {
		t.Fatal("tailscale serve --bg was called despite foreign serve target")
	}

	wantLocal := fmt.Sprintf("http://localhost:%d/", port)
	rawURL, err := os.ReadFile(filepath.Join(dir, "serve.url"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(rawURL)); got != wantLocal {
		t.Fatalf("serve.url = %q, want %q", got, wantLocal)
	}
	if got := srv.Runtime.Status().WebURL; got != wantLocal {
		t.Fatalf("Runtime.Status().WebURL = %q, want %q", got, wantLocal)
	}
	resp, err := httpGetWithHost(port, fmt.Sprintf("box.tail.ts.net:%d", httpsPort), "/")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("tailscale host status = %d, want 403 while staying local", resp.StatusCode)
	}
}
