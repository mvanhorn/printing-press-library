// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
//go:build windows

package rss

import (
	"fmt"
	"os"
)

// openRegularFileNoFollow rejects symlinks and non-regular files via Lstat before opening path read-only on Windows.
func openRegularFileNoFollow(path string) (*os.File, error) {
	lfi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if lfi.Mode()&os.ModeSymlink != 0 || !lfi.Mode().IsRegular() {
		return nil, fmt.Errorf("OPML path %q is not a regular file", path)
	}
	f, err := os.Open(path)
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
