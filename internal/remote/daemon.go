package remote

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	rt "github.com/fangwangme/tokenpulse/internal/runtime"
)

const detachStartTimeout = 5 * time.Second

type StartOutcome struct {
	AlreadyRunning bool
	ManagedBy      string
	URL            string
}

type StopOutcome struct {
	AlreadyStopped bool
}

type ServeManager struct {
	DataDir   string
	Status    func() (rt.StatusSnapshot, error)
	Launch    func(string) error
	Wait      func(string, time.Duration) (*LocalClient, error)
	StopServe func(string) error
}

func NewServeManager(dataDir string) *ServeManager {
	return &ServeManager{
		DataDir: dataDir,
		Status: func() (rt.StatusSnapshot, error) {
			status, err := NewLocalClient(dataDir).Status()
			if err != nil {
				return rt.StatusSnapshot{}, err
			}
			return *status, nil
		},
		Launch: launchDetachedServe,
		Wait:   WaitForSocket,
		StopServe: func(dataDir string) error {
			return stopDetachedServe(dataDir)
		},
	}
}

func (m *ServeManager) Start() (StartOutcome, error) {
	if status, err := m.Status(); err == nil {
		return StartOutcome{AlreadyRunning: true, ManagedBy: status.ManagedBy, URL: status.WebURL}, nil
	}
	if err := m.Launch(m.DataDir); err != nil {
		return StartOutcome{}, err
	}
	if _, err := m.Wait(m.DataDir, detachStartTimeout); err != nil {
		return StartOutcome{}, startTimeoutError(m.DataDir, err)
	}
	status, err := m.Status()
	if err != nil {
		return StartOutcome{}, fmt.Errorf("serve started but did not answer: %w", err)
	}
	return StartOutcome{ManagedBy: status.ManagedBy, URL: status.WebURL}, nil
}

func (m *ServeManager) Stop() (StopOutcome, error) {
	status, err := m.Status()
	if err != nil {
		return StopOutcome{AlreadyStopped: true}, nil
	}
	switch status.ManagedBy {
	case "daemon":
		if err := m.StopServe(m.DataDir); err != nil {
			return StopOutcome{}, err
		}
		return StopOutcome{}, nil
	case "systemd":
		return StopOutcome{}, errors.New("serve is managed by systemd; run `systemctl --user stop tokenpulse`")
	case "launchd":
		return StopOutcome{}, errors.New("serve is managed by launchd; run `launchctl bootout gui/$(id -u) ~/Library/LaunchAgents/com.tokenpulse.serve.plist`")
	case "standalone":
		return StopOutcome{}, errors.New("serve is hosted by a standalone TUI; quit that TUI session instead")
	default:
		return StopOutcome{}, fmt.Errorf("serve reports unknown management mode %q; refusing to stop it", status.ManagedBy)
	}
}

func startTimeoutError(dataDir string, err error) error {
	path, tail := latestLogTail(dataDir, 20)
	if tail == "" {
		return fmt.Errorf("serve did not start within %s: %w (no log file in %s)",
			detachStartTimeout, err, filepath.Join(dataDir, "log"))
	}
	return fmt.Errorf("serve did not start within %s: %w\nlog tail (%s):\n%s",
		detachStartTimeout, err, path, tail)
}

func latestLogTail(dataDir string, lines int) (string, string) {
	dir := filepath.Join(dataDir, "log")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", ""
	}
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && strings.HasPrefix(name, "tokenpulse-") && strings.HasSuffix(name, ".log") {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return "", ""
	}
	sort.Strings(names)
	path := filepath.Join(dir, names[len(names)-1])
	content, err := os.ReadFile(path)
	if err != nil {
		return path, ""
	}
	all := strings.Split(strings.TrimRight(string(content), "\n"), "\n")
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	return path, strings.Join(all, "\n")
}
