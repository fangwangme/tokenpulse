package tui

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/fangwangme/tokenpulse/internal/remote"
	rt "github.com/fangwangme/tokenpulse/internal/runtime"
	"github.com/fangwangme/tokenpulse/internal/usage"
)

// attachClient connects to an existing serve daemon when runtime.lock is held,
// or starts an in-process Runtime otherwise.
func attachClient(opts Options) (rt.Client, error) {
	lock, err := rt.AcquireLock(opts.DataDir)
	if err != nil {
		if errors.Is(err, rt.ErrLocked) {
			local, waitErr := remote.WaitForSocket(opts.DataDir, 2*time.Second)
			if waitErr != nil {
				return nil, waitErr
			}
			return remote.NewSocketClient(local), nil
		}
		return nil, err
	}
	return newInProcess(opts, lock, !opts.NoScan, !opts.NoScan)
}

func newInProcess(opts Options, lock *rt.Lock, initialRefresh, autoRefresh bool) (rt.Client, error) {
	usagePath := filepath.Join(opts.DataDir, "usage.db")
	if _, err := os.Stat(usagePath); err == nil {
		if err := usage.EnsureSchema(usagePath); err != nil {
			_ = lock.Release()
			return nil, err
		}
	}
	var logger *log.Logger
	var logFile *os.File
	if opts.Debug && opts.Scanner != nil {
		logDir := filepath.Join(opts.DataDir, "log")
		_ = os.MkdirAll(logDir, 0o755)
		file, err := os.OpenFile(filepath.Join(logDir, "tokenpulse-"+time.Now().Format("2006-01-02")+".log"),
			os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err == nil {
			logFile = file
			logger = log.New(file, "", log.LstdFlags)
			opts.Scanner.Debug = true
		}
	}
	engine, err := rt.New(opts.DataDir, opts.ConfigManager, opts.Scanner, "standalone", logger)
	if err != nil {
		if logFile != nil {
			_ = logFile.Close()
		}
		_ = lock.Release()
		return nil, err
	}
	stopSocket, sockErr := remote.StartLocalSocket(engine, opts.DataDir)
	if sockErr != nil {
		engine.SetWebState("", "local socket unavailable: "+sockErr.Error())
	}
	engine.WarmCache()
	engine.Start(rt.StartOptions{InitialRefresh: initialRefresh, AutoRefresh: autoRefresh})
	client := rt.NewInProcessClient(engine, lock)
	client.OnClose = func() {
		if stopSocket != nil {
			stopSocket()
		}
		if logFile != nil {
			_ = logFile.Close()
		}
	}
	return client, nil
}
