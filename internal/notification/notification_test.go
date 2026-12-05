package notification

import (
	"bytes"
	"runtime"
	"strings"
	"testing"

	"github.com/fangwangme/tokenpulse/internal/config"
)

func TestQuietNotificationWritesNoControlBytes(t *testing.T) {
	var out bytes.Buffer
	notifyQuotaRestored(config.NotificationTerminal, "none",
		[]Recovery{{Provider: "claude", WindowLabel: "5h", RemainingPercent: 50}}, &out, false)
	if out.Len() != 0 {
		t.Fatalf("quiet notification wrote %q", out.String())
	}
}

func TestTerminalNotificationRingsOnce(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("BEL is only emitted outside macOS")
	}
	var out bytes.Buffer
	notifyQuotaRestored(config.NotificationTerminal, "chime",
		[]Recovery{{Provider: "claude", WindowLabel: "5h", RemainingPercent: 50}}, &out, true)
	if strings.Count(out.String(), "\x07") != 1 {
		t.Fatalf("BEL count = %d, want 1: %q", strings.Count(out.String(), "\x07"), out.String())
	}
	if !strings.Contains(out.String(), "\x1b]9;TokenPulse:") {
		t.Fatalf("missing OSC 9: %q", out.String())
	}
}

func TestTerminalNotificationRingsOnceWithoutSound(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("BEL is only emitted outside macOS")
	}
	var out bytes.Buffer
	notifyQuotaRestored(config.NotificationTerminal, "none",
		[]Recovery{{Provider: "claude", WindowLabel: "5h", RemainingPercent: 50}}, &out, true)
	if strings.Count(out.String(), "\x07") != 1 {
		t.Fatalf("BEL count = %d, want 1: %q", strings.Count(out.String(), "\x07"), out.String())
	}
	if !strings.Contains(out.String(), "\x1b]9;TokenPulse:") {
		t.Fatalf("missing OSC 9: %q", out.String())
	}
}
