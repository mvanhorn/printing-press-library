// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.

//go:build unix

package pace

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"syscall"
	"time"
)

// wait holds an exclusive lock on the state file while it sleeps until the
// next free slot and records the new request time, so processes take turns.
func wait(req *http.Request, path string, gap time.Duration) error {
	// The file sits in the shared temp folder, so refuse a symlink or a file
	// another user made rather than write through it.
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600) // #nosec G304 -- path is DefaultStatePath or a test path, never user input
	if err != nil {
		return fmt.Errorf("opening request pacing file %s: %w", path, err)
	}
	defer f.Close()
	var st syscall.Stat_t
	if err := syscall.Fstat(int(f.Fd()), &st); err != nil {
		return fmt.Errorf("checking request pacing file: %w", err)
	}
	if int(st.Uid) != os.Getuid() {
		return fmt.Errorf("request pacing file %s belongs to another user; remove it", path)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("locking request pacing file: %w", err)
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN) //nolint:errcheck
	b, err := io.ReadAll(f)
	if err != nil {
		return fmt.Errorf("reading request pacing file: %w", err)
	}
	if d := nextSlot(readLast(b), time.Now(), gap); d > 0 {
		timer := time.NewTimer(d)
		select {
		case <-req.Context().Done():
			timer.Stop()
			return req.Context().Err()
		case <-timer.C:
		}
	}
	if err := f.Truncate(0); err != nil {
		return fmt.Errorf("writing request pacing file: %w", err)
	}
	if _, err := f.WriteAt([]byte(strconv.FormatInt(time.Now().UnixNano(), 10)), 0); err != nil {
		return fmt.Errorf("writing request pacing file: %w", err)
	}
	return nil
}
