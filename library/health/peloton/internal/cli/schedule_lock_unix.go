// Copyright 2026 Felix Banuchi and contributors. Licensed under Apache-2.0. See LICENSE.

//go:build !windows

package cli

import (
	"errors"
	"os"
	"syscall"
)

func tryScheduleLock(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) // #nosec G304 -- app-derived state path.
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EINTR) {
			return nil, errScheduleLockBusy
		}
		return nil, err
	}
	return func() { _ = f.Close() }, nil
}
