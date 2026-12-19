// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// stampTransport records when each request reached the network layer.
type stampTransport struct {
	mu    sync.Mutex
	times []time.Time
	sink  string // optional file shared across processes
}

func (s *stampTransport) RoundTrip(*http.Request) (*http.Response, error) {
	now := time.Now()
	s.mu.Lock()
	s.times = append(s.times, now)
	s.mu.Unlock()
	if s.sink != "" {
		f, err := os.OpenFile(s.sink, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err == nil {
			fmt.Fprintln(f, now.UnixNano())
			_ = f.Close()
		}
	}
	return &http.Response{StatusCode: 200, Body: http.NoBody, Header: http.Header{}}, nil
}

func assertSpaced(t *testing.T, times []time.Time, want int) {
	t.Helper()
	if len(times) != want {
		t.Fatalf("got %d requests, want %d", len(times), want)
	}
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	for i := 1; i < len(times); i++ {
		if gap := times[i].Sub(times[i-1]); gap < 950*time.Millisecond {
			t.Fatalf("requests %d and %d were %v apart, want >= 1s", i-1, i, gap)
		}
	}
}

// Separate pacers (as in concurrent MCP tool calls, each with its own
// client) sharing one stamp dir must never send two public requests inside
// one second.
func TestPublicPacerConcurrentPacersShareLimit(t *testing.T) {
	dir := t.TempDir()
	inner := &stampTransport{}
	const workers = 4
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rt := NewPublicPacer(inner, dir)
			req, _ := http.NewRequest(http.MethodGet, "https://nominatim.openstreetmap.org/search?q=x", nil)
			if _, err := rt.RoundTrip(req); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	assertSpaced(t, inner.times, workers)
}

const pacerHelperEnv = "NOMINATIM_PACER_HELPER_DIR"

// TestPacerHelperProcess is not a real test: the subprocess test re-runs the
// test binary with this test selected to act as a separate CLI process.
func TestPacerHelperProcess(t *testing.T) {
	dir := os.Getenv(pacerHelperEnv)
	if dir == "" {
		t.Skip("helper process only")
	}
	inner := &stampTransport{sink: filepath.Join(dir, "times.log")}
	rt := NewPublicPacer(inner, dir)
	for i := 0; i < 2; i++ {
		req, _ := http.NewRequest(http.MethodGet, "https://nominatim.openstreetmap.org/status", nil)
		if _, err := rt.RoundTrip(req); err != nil {
			t.Fatal(err)
		}
	}
}

// Two OS processes running at the same time share the 1 req/s budget.
func TestPublicPacerAcrossTwoProcesses(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns subprocesses")
	}
	dir := t.TempDir()
	var cmds []*exec.Cmd
	for i := 0; i < 2; i++ {
		cmd := exec.Command(os.Args[0], "-test.run=^TestPacerHelperProcess$", "-test.count=1")
		cmd.Env = append(os.Environ(), pacerHelperEnv+"="+dir)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		cmds = append(cmds, cmd)
	}
	for _, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("helper process: %v", err)
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "times.log"))
	if err != nil {
		t.Fatal(err)
	}
	var times []time.Time
	for _, line := range strings.Fields(string(raw)) {
		ns, err := strconv.ParseInt(line, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		times = append(times, time.Unix(0, ns))
	}
	assertSpaced(t, times, 4)
}
