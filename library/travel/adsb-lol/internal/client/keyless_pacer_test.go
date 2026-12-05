// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"fmt"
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

const testPaceInterval = 300 * time.Millisecond

func assertPaced(t *testing.T, times []time.Time, want int) {
	t.Helper()
	if len(times) != want {
		t.Fatalf("got %d requests, want %d", len(times), want)
	}
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	for i := 1; i < len(times); i++ {
		if gap := times[i].Sub(times[i-1]); gap < testPaceInterval-20*time.Millisecond {
			t.Fatalf("requests %d and %d were %v apart, want >= %v", i-1, i, gap, testPaceInterval)
		}
	}
}

// Concurrent goroutines (parallel sync workers, concurrent MCP calls) sharing
// one cache dir must not fire together.
func TestPaceKeylessConcurrentGoroutines(t *testing.T) {
	dir := t.TempDir()
	const workers = 5
	var mu sync.Mutex
	var times []time.Time
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := paceKeylessIn(context.Background(), dir, testPaceInterval); err != nil {
				t.Error(err)
				return
			}
			now := time.Now()
			mu.Lock()
			times = append(times, now)
			mu.Unlock()
		}()
	}
	wg.Wait()
	assertPaced(t, times, workers)
}

const keylessHelperEnv = "ADSB_LOL_PACER_HELPER_DIR"

// TestKeylessPacerHelperProcess is not a real test: the cross-process test
// re-runs the test binary with this test selected to act as a separate CLI.
func TestKeylessPacerHelperProcess(t *testing.T) {
	dir := os.Getenv(keylessHelperEnv)
	if dir == "" {
		t.Skip("helper process only")
	}
	for i := 0; i < 2; i++ {
		if err := paceKeylessIn(context.Background(), dir, testPaceInterval); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(filepath.Join(dir, "times.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintln(f, time.Now().UnixNano())
		_ = f.Close()
	}
}

// Separate OS processes started together share one budget through the lock.
func TestPaceKeylessAcrossProcesses(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns subprocesses")
	}
	dir := t.TempDir()
	var cmds []*exec.Cmd
	for i := 0; i < 3; i++ {
		cmd := exec.Command(os.Args[0], "-test.run=^TestKeylessPacerHelperProcess$", "-test.count=1")
		cmd.Env = append(os.Environ(), keylessHelperEnv+"="+dir)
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
	assertPaced(t, times, 6)
}

func TestPaceKeylessSkipsOtherHosts(t *testing.T) {
	t.Setenv("ADSB_LOL_MIN_INTERVAL", "10s")
	start := time.Now()
	for i := 0; i < 3; i++ {
		if err := paceKeyless(context.Background(), "http://127.0.0.1:1/v2/mil"); err != nil {
			t.Fatal(err)
		}
	}
	if time.Since(start) > time.Second {
		t.Fatal("non-adsb.lol hosts must not be paced")
	}
}
