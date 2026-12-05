// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/travel/adsb-lol/internal/cliutil"
)

// adsb.lol's keyless tier trips an undocumented 30-second burst window after
// a handful of requests, and each CLI invocation is its own process, so the
// in-process limiter cannot see earlier calls. paceKeyless spaces real
// requests to api.adsb.lol across processes through a timestamp file in the
// cache dir. ADSB_LOL_MIN_INTERVAL overrides the spacing ("0" disables it).
const defaultKeylessMinInterval = 6500 * time.Millisecond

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
	path := filepath.Join(dir, "adsb-lol-last-request")
	if b, err := os.ReadFile(path); err == nil {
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
	if os.MkdirAll(dir, 0o700) == nil {
		tmp := path + ".tmp" + strconv.Itoa(os.Getpid())
		if os.WriteFile(tmp, []byte(strconv.FormatInt(time.Now().UnixNano(), 10)), 0o600) == nil {
			_ = os.Rename(tmp, path)
		}
	}
	return nil
}
