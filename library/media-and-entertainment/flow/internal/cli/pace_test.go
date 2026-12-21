// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"encoding/json"
	"time"

	"bytes"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil/testenv"
)

// TestNovelPaceHelpWires smoke-tests that the pace command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelPaceHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"pace", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("pace --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "pace"} {
		if !strings.Contains(help, want) {
			t.Fatalf("pace --help missing %q in output:\n%s", want, help)
		}
	}
}

func burst(now time.Time, n int, every time.Duration, image bool) []paceEvent {
	out := make([]paceEvent, n)
	for i := 0; i < n; i++ {
		out[i] = paceEvent{At: now.Add(-time.Duration(i+1) * every), Image: image}
	}
	return out
}

func TestNextSafeFor(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	l := paceLimit{Window: 120 * time.Second, Trigger: 9}
	if got := nextSafeFor(burst(now, 7, 10*time.Second, false), now, l, false); !got.Equal(now) {
		t.Fatalf("7 in window: next safe %v, want now", got)
	}
	// 8 events at -10s..-80s: one must age out. Oldest is -80s, so safe at +40s+1s.
	got := nextSafeFor(burst(now, 8, 10*time.Second, false), now, l, false)
	if want := now.Add(41 * time.Second); !got.Equal(want) {
		t.Fatalf("8 in window: next safe %v, want %v", got, want)
	}
	// Videos do not count toward an images-only window.
	if got := nextSafeFor(burst(now, 100, time.Minute, false), now, paceLimit{Window: 24 * time.Hour, Trigger: 90}, true); !got.Equal(now) {
		t.Fatalf("videos counted as images: %v", got)
	}
}

func TestComputePace(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name            string
		media, handoffs []paceEvent
		risk            string
		wait            bool
	}{
		{"quiet", nil, nil, "low", false},
		{"six in two minutes", burst(now, 6, 15*time.Second, false), nil, "elevated", false},
		{"eight in two minutes", burst(now, 8, 10*time.Second, false), nil, "high", true},
		{"handoff counts win over media", burst(now, 2, 10*time.Second, false), burst(now, 9, 5*time.Second, false), "high", true},
		{"old activity is ignored", burst(now.Add(-time.Hour), 30, time.Second, false), nil, "low", false},
		{"daily image budget", nil, burst(now, 89, time.Minute*10, true), "high", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := computePace(c.media, c.handoffs, now)
			if r.Risk != c.risk {
				t.Fatalf("risk = %s, want %s (%+v)", r.Risk, c.risk, r.Windows)
			}
			if (r.WaitSeconds > 0) != c.wait {
				t.Fatalf("wait = %ds, want wait=%v", r.WaitSeconds, c.wait)
			}
			if len(r.Windows) != 3 {
				t.Fatalf("windows = %d", len(r.Windows))
			}
		})
	}
	// Over the limit: wait at least the 20-minute refusal window from the last submit.
	over := computePace(burst(now, 10, 5*time.Second, false), nil, now)
	if over.WaitSeconds < int((20*time.Minute - 5*time.Second).Seconds()) {
		t.Fatalf("over-limit wait = %ds, want about 20 minutes", over.WaitSeconds)
	}
	if !over.Windows[0].AtOrOverLimit || over.Windows[0].Count != 10 || over.Windows[0].FromMedia != 10 {
		t.Fatalf("window 120s = %+v", over.Windows[0])
	}
	peak := computePace(nil, nil, time.Date(2026, 12, 21, 15, 0, 0, 0, time.UTC))
	off := computePace(nil, nil, time.Date(2026, 12, 21, 17, 0, 0, 0, time.UTC))
	if !peak.PeakWindowActive || off.PeakWindowActive {
		t.Fatalf("peak window: 15:00=%v 17:00=%v", peak.PeakWindowActive, off.PeakWindowActive)
	}
}

func TestPaceCountsLocalHistory(t *testing.T) {
	testenv.Isolate(t)
	s := seedStore(t)
	now := time.Now().UTC()
	for i := 0; i < 9; i++ {
		ts := now.Add(-time.Duration(i*5+1) * time.Second).Format(time.RFC3339Nano)
		b, _ := json.Marshal(map[string]any{"item_id": "shot", "project_id": "4f6c2d1e-8a3b-4c5d-9e7f-1a2b3c4d5e6f", "kind": "video", "model": "veo_3_1_lite", "count": 1, "at": ts})
		if err := s.Upsert(handoffEventType, ts+"|shot", b); err != nil {
			t.Fatal(err)
		}
	}
	seedMedia(t, s, flowrpc.Media{ID: "eeeeeeee-5555-4555-8555-555555555555", Kind: "video", Status: "running", CreatedAt: now.Add(-20 * time.Second).Format(time.RFC3339)})
	s.Close()
	out, _, err := runCLI(t, "pace", "--agent")
	if err != nil {
		t.Fatal(err)
	}
	var r paceReport
	decodeResults(t, out, &r)
	if r.Risk != "high" || r.Windows[0].FromHandoffs != 9 || r.Windows[0].FromMedia != 1 || r.Windows[0].Count != 9 || r.WaitSeconds <= 0 {
		t.Fatalf("pace = %+v", r)
	}
}

func TestPaceEmptyStoreIsLow(t *testing.T) {
	testenv.Isolate(t)
	out, stderr, err := runCLI(t, "pace", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var r paceReport
	decodeResults(t, out, &r)
	if r.Risk != "low" || r.WaitSeconds != 0 || len(r.Notes) == 0 || !strings.Contains(stderr, "no local history") {
		t.Fatalf("empty pace = %+v stderr=%q", r, stderr)
	}
	if _, _, err := runCLI(t, "pace", "extra"); ExitCode(err) != 2 {
		t.Fatalf("pace with an argument should exit 2, got %d", ExitCode(err))
	}
}
