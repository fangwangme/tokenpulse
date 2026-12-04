package remote

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	rt "github.com/fangwangme/tokenpulse/internal/runtime"
)

func TestServeStartIsIdempotentWhenRunning(t *testing.T) {
	launched := 0
	manager := &ServeManager{
		DataDir: t.TempDir(),
		Status: func() (rt.StatusSnapshot, error) {
			return rt.StatusSnapshot{ManagedBy: "daemon", WebURL: "http://localhost:14120/"}, nil
		},
		Launch: func(string) error {
			launched++
			return nil
		},
		Wait: func(string, time.Duration) (*LocalClient, error) {
			t.Fatal("wait called for an already running server")
			return nil, nil
		},
	}
	outcome, err := manager.Start()
	if err != nil {
		t.Fatal(err)
	}
	if launched != 0 {
		t.Fatalf("started the server %d times while it was running", launched)
	}
	if !outcome.AlreadyRunning || outcome.ManagedBy != "daemon" || outcome.URL != "http://localhost:14120/" {
		t.Fatalf("outcome = %+v", outcome)
	}
}

func TestServeStopFollowsManagedBy(t *testing.T) {
	cases := []struct {
		managedBy string
		wantErr   string
		stopped   bool
	}{
		{"daemon", "", true},
		{"systemd", "systemctl --user stop tokenpulse", false},
		{"launchd", "launchctl bootout", false},
		{"standalone", "standalone TUI", false},
	}
	for _, tc := range cases {
		t.Run(tc.managedBy, func(t *testing.T) {
			stopped := false
			manager := &ServeManager{
				DataDir: t.TempDir(),
				Status: func() (rt.StatusSnapshot, error) {
					return rt.StatusSnapshot{ManagedBy: tc.managedBy}, nil
				},
				StopServe: func(string) error {
					stopped = true
					return nil
				},
			}
			outcome, err := manager.Stop()
			if tc.wantErr == "" {
				if err != nil || outcome.AlreadyStopped || !stopped {
					t.Fatalf("Stop() = %+v, %v, stopped=%v", outcome, err, stopped)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Stop() error = %v, want %q", err, tc.wantErr)
			}
			if stopped {
				t.Fatal("StopServe called for a server it does not own")
			}
		})
	}

	manager := &ServeManager{
		DataDir: t.TempDir(),
		Status: func() (rt.StatusSnapshot, error) {
			return rt.StatusSnapshot{}, errors.New("not running")
		},
		StopServe: func(string) error {
			t.Fatal("StopServe called for a stopped server")
			return nil
		},
	}
	outcome, err := manager.Stop()
	if err != nil || !outcome.AlreadyStopped {
		t.Fatalf("Stop() = %+v, %v, want already stopped", outcome, err)
	}
}

func TestServeStartTimeoutReportsLogTail(t *testing.T) {
	dataDir := t.TempDir()
	logDir := filepath.Join(dataDir, "log")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(logDir, "tokenpulse-2026-12-05.log")
	if err := os.WriteFile(logPath, []byte("first line\nbind: address already in use\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	launched := 0
	manager := &ServeManager{
		DataDir: dataDir,
		Status: func() (rt.StatusSnapshot, error) {
			return rt.StatusSnapshot{}, errors.New("not running")
		},
		Launch: func(string) error {
			launched++
			return nil
		},
		Wait: func(string, time.Duration) (*LocalClient, error) {
			return nil, errors.New("socket did not appear")
		},
	}
	_, err := manager.Start()
	if err == nil {
		t.Fatal("expected a timeout error")
	}
	if launched != 1 {
		t.Fatalf("launched = %d, want 1", launched)
	}
	for _, want := range []string{"did not start within", "log tail", logPath, "bind: address already in use"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %v, want it to contain %q", err, want)
		}
	}
}

func TestServeStartReturnsRunningStatus(t *testing.T) {
	statusCalls := 0
	waited := false
	manager := &ServeManager{
		DataDir: t.TempDir(),
		Status: func() (rt.StatusSnapshot, error) {
			statusCalls++
			if statusCalls == 1 {
				return rt.StatusSnapshot{}, errors.New("not running")
			}
			return rt.StatusSnapshot{ManagedBy: "daemon", WebURL: "https://tokenpulse.test/"}, nil
		},
		Launch: func(string) error { return nil },
		Wait: func(string, time.Duration) (*LocalClient, error) {
			waited = true
			return &LocalClient{}, nil
		},
	}
	outcome, err := manager.Start()
	if err != nil {
		t.Fatal(err)
	}
	if !waited || outcome.AlreadyRunning || outcome.ManagedBy != "daemon" || outcome.URL != "https://tokenpulse.test/" {
		t.Fatalf("waited=%v outcome=%+v", waited, outcome)
	}
}
