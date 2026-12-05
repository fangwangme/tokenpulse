//go:build !unix

package remote

import (
	"errors"

	rt "github.com/fangwangme/tokenpulse/internal/runtime"
)

func launchDetachedServe(dataDir string) error {
	return errors.New("starting background serve is supported on Linux and macOS")
}

func StartDetachedServe(dataDir string) (*LocalClient, error) {
	return nil, errors.New("starting background serve is supported on Linux and macOS")
}

func StopDaemonAndAcquire(dataDir string) (*rt.Lock, error) {
	return nil, errors.New("stopping background serve is supported on Linux and macOS")
}

func stopDetachedServe(dataDir string) error {
	return errors.New("stopping background serve is supported on Linux and macOS")
}
