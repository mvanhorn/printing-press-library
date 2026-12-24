// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/travel/adsb-lol/internal/cliutil"
)

// adsb.lol's keyless tier trips an undocumented 30-second burst window after
// a handful of requests. CLI invocations, MCP tool calls and sync workers can
// all hit it at once, so paceKeyless spaces real requests to api.adsb.lol
// through a stamp file in the cache dir. An exclusive file lock (flock or
// LockFileEx) is held across read, wait and write so concurrent processes
// queue instead of reading the same stamp, and keylessSlot serializes
// goroutines in one process. Every wait (slot, file lock, interval) selects
// on ctx so a cancelled call returns at once. ADSB_LOL_MIN_INTERVAL overrides the spacing
// ("0" disables it).
const defaultKeylessMinInterval = 6500 * time.Millisecond

const keylessStampFile = "adsb-lol-last-request"

// keylessSlot is a 1-slot semaphore; unlike sync.Mutex it can be abandoned
// when ctx is cancelled.
var keylessSlot = make(chan struct{}, 1)

func keylessMinInterval() time.Duration {
	if v := strings.TrimSpace(os.Getenv("ADSB_LOL_MIN_INTERVAL")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d >= 0 {
			return d
		}
		if v == "0" {
			return 0
		}
	}
	return defaultKeylessMinInterval
}

func paceKeyless(ctx context.Context, targetURL string) error {
	interval := keylessMinInterval()
	if interval <= 0 || cliutil.IsVerifyEnv() {
		return nil
	}
	u, err := url.Parse(targetURL)
	if err != nil || !strings.EqualFold(u.Hostname(), "api.adsb.lol") {
		return nil
	}
	dir, err := cliutil.CacheDir()
	if err != nil || dir == "" {
		return nil
	}
	return paceKeylessIn(ctx, dir, interval)
}

// paceKeylessIn waits until interval has passed since the last stamped
// request in dir, then stamps now. Pacing is best effort: if the stamp file
// cannot be opened or locked, the request goes ahead unpaced.
func paceKeylessIn(ctx context.Context, dir string, interval time.Duration) error {
	select {
	case keylessSlot <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-keylessSlot }()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil
	}
	path := filepath.Join(dir, keylessStampFile)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600) // #nosec G304 -- fixed filename under the CLI cache dir.
	if err != nil {
		return nil
	}
	defer f.Close()
	if err := lockFile(ctx, f); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return nil
	}
	defer func() { _ = unlockFile(f) }()

	if b, err := io.ReadAll(f); err == nil {
		if ns, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64); err == nil {
			wait := time.Until(time.Unix(0, ns).Add(interval))
			if wait > interval {
				wait = interval
			}
			if wait > 0 {
				t := time.NewTimer(wait)
				select {
				case <-ctx.Done():
					t.Stop()
					return ctx.Err()
				case <-t.C:
				}
			}
		}
	}
	if err := f.Truncate(0); err == nil {
		_, _ = f.WriteAt([]byte(strconv.FormatInt(time.Now().UnixNano(), 10)), 0)
	}
	return nil
}
