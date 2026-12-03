// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.

//go:build unix

package pace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"syscall"
	"time"
)

// wait reserves the next free slot and sleeps until it. The lock is held only
// while reading and writing the reservation, never while sleeping, so a
// request queued behind another process can still stop on cancellation.
func wait(req *http.Request, path string, gap time.Duration) error {
	ctx := req.Context()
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
	slot, err := reserve(ctx, f, gap)
	if err != nil {
		return err
	}
	if d := time.Until(slot); d > 0 {
		timer := time.NewTimer(d)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	return nil
}

// lockRetry is how often a blocked process tries the lock again.
const lockRetry = 20 * time.Millisecond

// reserve takes the lock without blocking (retrying until ctx ends), books the
// first slot at least gap after the last booked one, and releases the lock.
func reserve(ctx context.Context, f *os.File, gap time.Duration) (time.Time, error) {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			return time.Time{}, fmt.Errorf("locking request pacing file: %w", err)
		}
		select {
		case <-ctx.Done():
			return time.Time{}, ctx.Err()
		case <-time.After(lockRetry):
		}
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN) //nolint:errcheck
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return time.Time{}, fmt.Errorf("reading request pacing file: %w", err)
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return time.Time{}, fmt.Errorf("reading request pacing file: %w", err)
	}
	now := time.Now()
	slot := now.Add(nextSlot(readLast(b), now, gap))
	if err := f.Truncate(0); err != nil {
		return time.Time{}, fmt.Errorf("writing request pacing file: %w", err)
	}
	if _, err := f.WriteAt([]byte(strconv.FormatInt(slot.UnixNano(), 10)), 0); err != nil {
		return time.Time{}, fmt.Errorf("writing request pacing file: %w", err)
	}
	return slot, nil
}
