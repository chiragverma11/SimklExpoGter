package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const staleLockAge = 2 * time.Minute

// AcquireFileLock takes an exclusive lock so only one process refreshes the
// shared Simkl grant at a time. Simkl invalidates the previous access token on
// every refresh, so concurrent refreshes from the scheduled runner, GUI or CLI
// would otherwise cut each other off.
//
// The lock is a plain O_CREATE|O_EXCL file, which works on every platform this
// app targets. A lock older than staleLockAge is treated as abandoned.
func AcquireFileLock(path string, timeout time.Duration) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}

	deadline := time.Now().Add(timeout)
	for {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = fmt.Fprintf(file, "%d %s\n", os.Getpid(), time.Now().UTC().Format(time.RFC3339))
			_ = file.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		if !os.IsExist(err) {
			return nil, err
		}

		if info, statErr := os.Stat(path); statErr == nil && time.Since(info.ModTime()) > staleLockAge {
			_ = os.Remove(path)
			continue
		}

		if time.Now().After(deadline) {
			return nil, errors.New("timed out waiting for the settings token lock")
		}
		time.Sleep(100 * time.Millisecond)
	}
}
