// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// WikimediaHost is the AQS REST API host.
const WikimediaHost = "wikimedia.org"

// MinWikimediaInterval spaces request starts so the CLI stays polite: the
// AQS storage layer answers bursts of uncached reads with 429. Commands in
// this CLI also send their own requests one at a time.
const MinWikimediaInterval = time.Second

func isWikimediaHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	return h == WikimediaHost || strings.HasSuffix(h, "."+WikimediaHost)
}

// wikimediaPacer spaces requests to wikimedia.org at least interval apart
// across every process sharing lockPath: the CLI, the MCP server, and the CLI
// children its mirrored tools spawn. It holds an exclusive OS file lock while
// it reads the last request start, sleeps out the rest of the interval, and
// writes the new time, so two request starts are never closer than interval.
type wikimediaPacer struct {
	next     http.RoundTripper
	lockPath string
	interval time.Duration
	mu       sync.Mutex
}

// NewWikimediaPacer wraps next so wikimedia.org requests share one pacing
// budget across processes using stampDir. Other hosts pass straight through.
func NewWikimediaPacer(next http.RoundTripper, stampDir string) http.RoundTripper {
	if next == nil {
		next = http.DefaultTransport
	}
	if stampDir == "" {
		return next
	}
	return &wikimediaPacer{next: next, lockPath: filepath.Join(stampDir, "wikimedia-aqs.lock"), interval: MinWikimediaInterval}
}

func (p *wikimediaPacer) RoundTrip(req *http.Request) (*http.Response, error) {
	if !isWikimediaHost(req.URL.Hostname()) {
		return p.next.RoundTrip(req)
	}
	if err := p.wait(req.Context()); err != nil {
		return nil, err
	}
	return p.next.RoundTrip(req)
}

func (p *wikimediaPacer) wait(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(p.lockPath), 0o700); err != nil {
		return fmt.Errorf("wikimedia pacer: %w", err)
	}
	f, err := os.OpenFile(p.lockPath, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return fmt.Errorf("wikimedia pacer: %w", err)
	}
	defer f.Close()
	if err := lockFile(ctx, f); err != nil {
		return fmt.Errorf("wikimedia pacer: %w", err)
	}
	defer func() { _ = unlockFile(f) }()

	if last := readPacerStamp(f); !last.IsZero() {
		wait := p.interval - time.Since(last)
		if wait > p.interval {
			wait = p.interval // clock moved backwards; never wait longer than one interval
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
