// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.

// Package pace spaces requests to TheSportsDB across every process of this CLI
// on the machine. TheSportsDB counts requests per key per minute (30 free,
// 100 premium), and a script that runs the CLI in a loop starts a new process
// each time, so a limiter inside one process cannot keep the total in bounds.
package pace

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Minimum gaps between two requests, well above the documented limits: at 2.1 s TheSportsDB still sent HTTP 429 on 2026-12-02.
const (
	FreeGap    = 3 * time.Second
	PremiumGap = 650 * time.Millisecond
)

// host is the only host this package paces.
const host = "www.thesportsdb.com"

// Transport waits until Gap has passed since the last paced request by any
// process, then sends the request.
type Transport struct {
	Base http.RoundTripper
	Gap  time.Duration
	// StatePath is the file that holds the last request time and is locked
	// while a process waits its turn.
	StatePath string
}

// DefaultStatePath returns a per-user file in the system temp folder.
func DefaultStatePath() string {
	return filepath.Join(os.TempDir(), "thesportsdb-pp-cli-"+strconv.Itoa(os.Getuid())+".pace")
}

// RoundTrip implements http.RoundTripper.
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	if t.Gap > 0 && req.URL != nil && strings.EqualFold(req.URL.Hostname(), host) {
		if err := wait(req, t.StatePath, t.Gap); err != nil {
			return nil, err
		}
	}
	return base.RoundTrip(req)
}

// nextSlot returns how long to sleep, given the last request time and now.
func nextSlot(last, now time.Time, gap time.Duration) time.Duration {
	if last.IsZero() || now.Sub(last) >= gap {
		return 0
	}
	if now.Before(last) {
		// The clock went back; wait one gap rather than an unbounded time.
		return gap
	}
	return gap - now.Sub(last)
}

// readLast parses the stored time; an empty or broken file means "never".
func readLast(b []byte) time.Time {
	n, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(0, n)
}
