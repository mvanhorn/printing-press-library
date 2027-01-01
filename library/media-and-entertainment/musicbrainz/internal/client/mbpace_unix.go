// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

//go:build unix

package client

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/musicbrainz/internal/cliutil"
)

const (
	// mbPaceInterval is MusicBrainz's documented per-IP budget: one request per second.
	mbPaceInterval = time.Second
	// mbLockWaitCap bounds how long a process waits for the shared lock (ctx
	// still cancels sooner). It is long enough for dozens of contending
	// processes at 1 req/s, while a stopped or wedged peer can never hang this
	// process; past the cap it waits one full interval and then sends.
	mbLockWaitCap = 30 * time.Second
	mbLockPoll    = 20 * time.Millisecond
)

// paceLockPath returns a lock file inside a private (0700, owner-checked)
// per-user directory under the temp dir. The temp dir stays shared across
// processes even when callers point HOME or XDG dirs at per-run sandboxes.
func paceLockPath() (string, bool) {
	uid := os.Getuid()
	dir := filepath.Join(os.TempDir(), "musicbrainz-pp-cli-"+strconv.Itoa(uid))
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", false
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || fi.Mode().Perm()&0o077 != 0 {
		return "", false
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != uid {
		return "", false
	}
	return filepath.Join(dir, "ratelimit.lock"), true
}

// paceAcrossProcesses serializes request starts across every musicbrainz-pp-cli
// process this user runs (CLI invocations, MCP server, parallel agents) so they
// share the per-IP 1 req/s budget instead of each pacing independently. The last
// request time is kept in a flock-guarded file. Any filesystem or lock problem
// degrades to the in-process limiter alone; the wait honors ctx. Loopback
// targets (local mocks and test servers) are not paced.
func paceAcrossProcesses(ctx context.Context, targetURL string) error {
	if cliutil.IsVerifyEnv() || isLoopbackURL(targetURL) {
		return nil
	}
	path, ok := paceLockPath()
	if !ok {
		return nil
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600) // #nosec G304 -- private per-user dir.
	if err != nil {
		return nil
	}
	defer f.Close()
	deadline := time.Now().Add(mbLockWaitCap)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return nil
		}
		if time.Now().After(deadline) {
			return sleepCtx(ctx, mbPaceInterval)
		}
		if err := sleepCtx(ctx, mbLockPoll); err != nil {
			return err
		}
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	buf := make([]byte, 32)
	n, _ := f.ReadAt(buf, 0)
	if last, perr := strconv.ParseInt(strings.TrimSpace(string(buf[:n])), 10, 64); perr == nil {
		if wait := time.Until(time.Unix(0, last).Add(mbPaceInterval)); wait > 0 && wait <= mbPaceInterval {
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

func isLoopbackURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := u.Hostname()
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
