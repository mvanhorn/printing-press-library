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

// PublicOSRMHost is the FOSSGIS-operated OSRM demo server. Its usage policy
// (https://github.com/Project-OSRM/osrm-backend/wiki/Demo-server) allows at
// most 1 request per second.
const PublicOSRMHost = "router.project-osrm.org"

// isPublicOSRMHost compares case-insensitively and ignores a trailing root dot.
func isPublicOSRMHost(host string) bool {
	return strings.EqualFold(strings.TrimSuffix(host, "."), PublicOSRMHost)
}

// demoPacer spaces requests to the demo server at least minDemoInterval
// apart across every process that shares lockPath: the CLI, the MCP server
// and the CLI children its mirrored tools spawn. The in-process limiter only
// paces one process, and each MCP tool call or shell loop iteration starts a
// fresh one.
//
// The pacer holds an exclusive OS file lock (flock on Unix, LockFileEx on
// Windows) while it reads the last request time, sleeps until a full
// interval has passed and writes the new time, so two callers can never both
// see the same old timestamp and send together.
type demoPacer struct {
	next     http.RoundTripper
	lockPath string
	mu       sync.Mutex
}

const minDemoInterval = time.Second

// NewDemoPacer wraps next so requests to router.project-osrm.org are spaced at
// least one second apart across processes sharing stampDir. Requests to any
// other host (a self-hosted OSRM) pass straight through.
func NewDemoPacer(next http.RoundTripper, stampDir string) http.RoundTripper {
	if next == nil {
		next = http.DefaultTransport
	}
	if stampDir == "" {
		return next
	}
	return &demoPacer{next: next, lockPath: filepath.Join(stampDir, "osrm-demo.lock")}
}

func (p *demoPacer) RoundTrip(req *http.Request) (*http.Response, error) {
	if !isPublicOSRMHost(req.URL.Hostname()) {
		return p.next.RoundTrip(req)
	}
	if err := p.wait(req.Context()); err != nil {
		return nil, err
	}
	return p.next.RoundTrip(req)
}

func (p *demoPacer) wait(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(p.lockPath), 0o700); err != nil {
		return fmt.Errorf("demo server pacer: %w", err)
	}
	f, err := os.OpenFile(p.lockPath, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return fmt.Errorf("demo server pacer: %w", err)
	}
	defer f.Close()
	if err := lockFile(ctx, f); err != nil {
		return fmt.Errorf("demo server pacer: %w", err)
	}
	defer func() { _ = unlockFile(f) }()

	if last := readPacerStamp(f); !last.IsZero() {
		wait := minDemoInterval - time.Since(last)
		if wait > minDemoInterval {
			wait = minDemoInterval // clock moved backwards; never wait longer than one interval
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
