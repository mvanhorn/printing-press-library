// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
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
// minPublicInterval apart across separate CLI processes. The in-process
// limiter only paces one process; a shell loop or an agent running the CLI
// back to back starts a fresh limiter each time. The pacer keeps the time of
// the last public request in a stamp file under the cache directory and
// sleeps until a full interval has passed since then.
type publicPacer struct {
	next      http.RoundTripper
	stampPath string
	mu        sync.Mutex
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
	return &publicPacer{next: next, stampPath: filepath.Join(stampDir, "public-nominatim-last-request")}
}

func (p *publicPacer) RoundTrip(req *http.Request) (*http.Response, error) {
	if !isPublicHost(req.URL.Hostname()) {
		return p.next.RoundTrip(req)
	}
	p.mu.Lock()
	if info, err := os.Stat(p.stampPath); err == nil {
		if wait := minPublicInterval - time.Since(info.ModTime()); wait > 0 && wait <= minPublicInterval {
			timer := time.NewTimer(wait)
			select {
			case <-req.Context().Done():
				timer.Stop()
				p.mu.Unlock()
				return nil, req.Context().Err()
			case <-timer.C:
			}
		}
	}
	p.touch()
	p.mu.Unlock()
	return p.next.RoundTrip(req)
}

func (p *publicPacer) touch() {
	now := time.Now()
	if err := os.Chtimes(p.stampPath, now, now); err == nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p.stampPath), 0o700); err != nil {
		return
	}
	if f, err := os.OpenFile(p.stampPath, os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		_ = f.Close()
	}
}
