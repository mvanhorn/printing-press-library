// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
//go:build !windows

package rss

import (
	"fmt"
	"os"
	"syscall"
)

// openRegularFileNoFollow opens path read-only without following symlinks or blocking on FIFOs.
func openRegularFileNoFollow(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("OPML path %q is not a regular file", path)
	}
	return f, nil
}
