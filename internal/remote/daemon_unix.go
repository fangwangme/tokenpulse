//go:build unix

package remote

import (
	"os"
	"os/exec"
	"syscall"
	"time"

	rt "github.com/fangwangme/tokenpulse/internal/runtime"
)

func launchDetachedServe(dataDir string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(executable, "serve", "--quiet")
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func StartDetachedServe(dataDir string) (*LocalClient, error) {
	if err := launchDetachedServe(dataDir); err != nil {
		return nil, err
	}
	client, err := WaitForSocket(dataDir, detachStartTimeout)
	if err != nil {
		return nil, startTimeoutError(dataDir, err)
	}
	return client, nil
}

func StopDaemonAndAcquire(dataDir string) (*rt.Lock, error) {
	local := NewLocalClient(dataDir)
	if err := local.Shutdown(); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(5 * time.Second)
	var lastErr error
	for {
		lock, err := rt.AcquireLock(dataDir)
		if err == nil {
			return lock, nil
		}
		lastErr = err
		if time.Now().After(deadline) {
			return nil, lastErr
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func stopDetachedServe(dataDir string) error {
	lock, err := StopDaemonAndAcquire(dataDir)
	if err != nil {
		return err
	}
	return lock.Release()
}
