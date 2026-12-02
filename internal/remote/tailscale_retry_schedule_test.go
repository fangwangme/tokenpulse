package remote

import (
	"context"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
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
