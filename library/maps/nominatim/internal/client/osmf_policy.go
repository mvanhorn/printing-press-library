// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PublicNominatimHost is the OSMF-operated public Nominatim server. Its usage
// policy (https://operations.osmfoundation.org/policies/nominatim/) allows at
// most 1 request per second, so the client never runs faster than that
// against this host, whatever --rate-limit says.
const PublicNominatimHost = "nominatim.openstreetmap.org"

// PublicMaxRequestsPerSecond is the OSMF ceiling for the public server.
const PublicMaxRequestsPerSecond = 1.0

// IsPublicNominatim reports whether baseURL points at the OSMF public server.
func IsPublicNominatim(baseURL string) bool {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return false
	}
	return isPublicHost(u.Hostname())
}

// isPublicHost compares case-insensitively and ignores a trailing root dot,
// so "Nominatim.OpenStreetMap.org." is still the public server.
func isPublicHost(host string) bool {
	return strings.EqualFold(strings.TrimSuffix(host, "."), PublicNominatimHost)
}

// policyRateLimit clamps the requested rate to the OSMF ceiling when baseURL
// is the public server. A rate of 0 (disabled) or anything above 1 req/s
// becomes 1 req/s there. Self-hosted instances keep the requested rate.
func policyRateLimit(baseURL string, requested float64) float64 {
	if !IsPublicNominatim(baseURL) {
		return requested
	}
	if requested <= 0 || requested > PublicMaxRequestsPerSecond {
		return PublicMaxRequestsPerSecond
	}
	return requested
}

// SetBaseURL points the client at another Nominatim server and re-applies the
// public-server rate ceiling, so switching to nominatim.openstreetmap.org
// mid-command can never lift the 1 req/s limit.
func (c *Client) SetBaseURL(baseURL string) {
	c.BaseURL = strings.TrimRight(baseURL, "/")
	if !IsPublicNominatim(c.BaseURL) {
		return
	}
	// Always install a fresh fixed limiter: an adaptive limiter that is under
	// 1 req/s right now could still ramp above it later.
	c.limiter = newRateLimiter(policyRateLimit(c.BaseURL, c.RateLimit()))
}

// publicPacer spaces requests to the public server at least
// minPublicInterval apart across every process that shares stampDir: the
// CLI, the MCP server and the CLI children it spawns. The in-process limiter
// only paces one process, so a shell loop, an agent running the CLI back to
// back, or concurrent MCP tool calls would each start a fresh limiter.
//
// The pacer takes an exclusive OS file lock (flock on Unix, LockFileEx on
// Windows) on a lock file, reads the last request time stored in it, sleeps
// until a full interval has passed, writes the new time and only then
// releases the lock. Holding the lock across read, wait and write means two
// callers can never both see the same old timestamp and send together.
type publicPacer struct {
	next     http.RoundTripper
	lockPath string
	mu       sync.Mutex
}

const minPublicInterval = time.Second

// NewPublicPacer wraps next so requests to nominatim.openstreetmap.org are
// spaced at least one second apart across processes sharing stampDir.
// Requests to any other host pass straight through.
func NewPublicPacer(next http.RoundTripper, stampDir string) http.RoundTripper {
	if next == nil {
		next = http.DefaultTransport
	}
	if stampDir == "" {
		return next
	}
	return &publicPacer{next: next, lockPath: filepath.Join(stampDir, "public-nominatim.lock")}
}

func (p *publicPacer) RoundTrip(req *http.Request) (*http.Response, error) {
	if !isPublicHost(req.URL.Hostname()) {
		return p.next.RoundTrip(req)
	}
	if err := p.wait(req.Context()); err != nil {
		return nil, err
	}
	return p.next.RoundTrip(req)
}

// wait blocks until this caller owns the next public-server slot.
func (p *publicPacer) wait(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(p.lockPath), 0o700); err != nil {
		return fmt.Errorf("public server pacer: %w", err)
	}
	f, err := os.OpenFile(p.lockPath, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return fmt.Errorf("public server pacer: %w", err)
	}
	defer f.Close()
	if err := lockFile(ctx, f); err != nil {
		return fmt.Errorf("public server pacer: %w", err)
	}
	defer func() { _ = unlockFile(f) }()

	last := readPacerStamp(f)
	if !last.IsZero() {
		wait := minPublicInterval - time.Since(last)
		if wait > minPublicInterval {
			wait = minPublicInterval // clock moved backwards; never wait longer than one interval
		}
		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	return writePacerStamp(f, time.Now())
}

func readPacerStamp(f *os.File) time.Time {
	buf := make([]byte, 32)
	n, _ := f.ReadAt(buf, 0)
	ns, err := strconv.ParseInt(strings.TrimSpace(string(buf[:n])), 10, 64)
	if err != nil || ns <= 0 {
		return time.Time{}
	}
	return time.Unix(0, ns)
}

func writePacerStamp(f *os.File, t time.Time) error {
	if err := f.Truncate(0); err != nil {
		return err
	}
	_, err := f.WriteAt([]byte(strconv.FormatInt(t.UnixNano(), 10)), 0)
	return err
}
