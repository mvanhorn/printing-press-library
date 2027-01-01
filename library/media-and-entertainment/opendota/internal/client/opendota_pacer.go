// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: cross-process request pacing for the OpenDota free tier.

package client

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/opendota/internal/cliutil"
)

// paceInterval keeps every opendota-pp-cli process on this machine, together,
// under the free tier's 60 requests/minute (~37/min, leaving headroom for
// rolling-window jitter and other clients on the same IP). The in-process
// limiter only paces one process, so agents running several commands back to
// back (or in parallel) would otherwise burst past the per-minute bucket.
const paceInterval = 1600 * time.Millisecond

// paceLockPoll is how often a waiting process retries the shared lock.
const paceLockPoll = 20 * time.Millisecond

// paceAcrossProcesses waits until paceInterval has passed since the last
// request any process recorded in the shared pace file. Waiting honors ctx,
// both while queued for the lock and while sleeping out the interval. Any
// filesystem failure disables pacing rather than blocking the request.
func paceAcrossProcesses(ctx context.Context) error {
	dir, err := cliutil.CacheDir()
	if err != nil {
		return nil
	}
	return paceWithFile(ctx, filepath.Join(dir, "pace.lock"))
}

func paceWithFile(ctx context.Context, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600) // #nosec G304 -- app-owned cache path.
	if err != nil {
		return nil
	}
	defer f.Close()
	locked, err := acquirePaceLock(ctx, f)
	if err != nil {
		return err
	}
	if !locked {
		return nil
	}
	defer func() { _ = unlockPaceFile(f) }()
	buf := make([]byte, 32)
	n, _ := f.ReadAt(buf, 0)
	if last, perr := strconv.ParseInt(strings.TrimSpace(string(buf[:n])), 10, 64); perr == nil {
		if wait := time.Until(time.Unix(0, last).Add(paceInterval)); wait > 0 && wait <= paceInterval {
			if err := sleepCtx(ctx, wait); err != nil {
				return err
			}
		}
	}
	if err := f.Truncate(0); err == nil {
		_, _ = f.WriteAt([]byte(strconv.FormatInt(time.Now().UnixNano(), 10)), 0)
	}
	return nil
}

// acquirePaceLock polls a non-blocking exclusive lock until it is acquired or
// ctx ends. It returns locked=false (pace skipped) when the platform cannot lock.
func acquirePaceLock(ctx context.Context, f *os.File) (bool, error) {
	for {
		ok, err := tryLockPaceFile(f)
		if err != nil {
			return false, nil
		}
		if ok {
			return true, nil
		}
		if err := sleepCtx(ctx, paceLockPoll); err != nil {
			return false, err
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
