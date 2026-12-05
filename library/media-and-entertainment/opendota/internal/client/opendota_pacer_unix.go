// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: cross-process request pacing for the OpenDota free tier.

//go:build unix

package client

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/opendota/internal/cliutil"
)

// paceInterval keeps every opendota-pp-cli process on this machine, together,
// under the free tier's 60 requests/minute. The in-process limiter only paces
// one process, so agents running several commands back to back (or in
// parallel) would otherwise burst past the per-minute bucket.
const paceInterval = 1100 * time.Millisecond

// paceAcrossProcesses waits until paceInterval has passed since the last
// request any process recorded in the shared pace file. Any filesystem
// failure disables pacing rather than blocking the request.
func paceAcrossProcesses(ctx context.Context) error {
	dir, err := cliutil.CacheDir()
	if err != nil {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil
	}
	f, err := os.OpenFile(filepath.Join(dir, "pace.lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil
	}
	defer f.Close()
	fd := int(f.Fd())
	if err := syscall.Flock(fd, syscall.LOCK_EX); err != nil {
		return nil
	}
	defer func() { _ = syscall.Flock(fd, syscall.LOCK_UN) }()
	buf := make([]byte, 32)
	n, _ := f.ReadAt(buf, 0)
	if last, perr := strconv.ParseInt(strings.TrimSpace(string(buf[:n])), 10, 64); perr == nil {
		if wait := time.Until(time.Unix(0, last).Add(paceInterval)); wait > 0 && wait <= paceInterval {
			t := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				t.Stop()
				return ctx.Err()
			case <-t.C:
			}
		}
	}
	if err := f.Truncate(0); err == nil {
		_, _ = f.WriteAt([]byte(strconv.FormatInt(time.Now().UnixNano(), 10)), 0)
	}
	return nil
}
