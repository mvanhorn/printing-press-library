// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil/testenv"
)

// TestNovelQueueEstimateHelpWires smoke-tests that the queue estimate command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelQueueEstimateHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"queue", "estimate", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("queue estimate --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "estimate"} {
		if !strings.Contains(help, want) {
			t.Fatalf("queue estimate --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestQueueEstimatePricesFileAgainstBalance(t *testing.T) {
	testenv.Isolate(t)
	runwayFake(t, 200)
	path := writeQueue(t, QueueFile{Version: 1, ProjectID: "4f6c2d1e-8a3b-4c5d-9e7f-1a2b3c4d5e6f", Items: []QueueItem{
		{ID: "shot-01", Kind: "video", Model: "macaron_cookie_t2v_8s", DurationSec: 8, Count: 1, Status: QueuePending},
		{ID: "shot-02", Kind: "video", Model: "veo_3_1_lite", DurationSec: 8, Count: 2, Status: QueuePending},
		{ID: "shot-03", Kind: "video", Model: "veo_3_1_lite", DurationSec: 5, Count: 1, Status: QueuePending},
		{ID: "shot-04", Kind: "video", Model: "macaron_cookie_t2v_8s", DurationSec: 8, Count: 1, Status: QueuePending},
		{ID: "done-01", Kind: "video", Model: "macaron_cookie_t2v_8s", DurationSec: 8, Count: 1, Status: QueueProduced, WorkflowIDs: []string{"9b1d3c5e-7f2a-4b6c-8d0e-1f3a5b7c9d2e"}},
	}})
	out, _, err := runCLI(t, "queue", "estimate", path, "--agent")
	if err != nil {
		t.Fatalf("estimate: %v\n%s", err, out)
	}
	var r queueEstimateReport
	decodeResults(t, out, &r)
	if r.SkippedItems != 1 || len(r.Items) != 4 {
		t.Fatalf("skipped=%d items=%d, want the produced item skipped", r.SkippedItems, len(r.Items))
	}
	if r.TotalCredits != 68 || r.Balance != 50 || r.Affordable == nil || *r.Affordable || r.RemainingAfter != -18 {
		t.Fatalf("totals = %+v, want 24+20+24=68 vs 50, not affordable", r.estimateSummary)
	}
	if len(r.ItemsOverBudget) != 1 || r.ItemsOverBudget[0] != "shot-04" {
		t.Fatalf("over budget = %v, want [shot-04]", r.ItemsOverBudget)
	}
	bad := r.Items[2]
	if bad.Valid || bad.Cost != nil || len(bad.Findings) == 0 || bad.Findings[0].Code != resDurationNotOffered {
		t.Fatalf("5s Veo Lite should be a duration finding: %+v", bad)
	}
	if r.InvalidItems != 1 {
		t.Fatalf("invalid items = %d", r.InvalidItems)
	}
	// --all-items also prices the produced one.
	out, _, err = runCLI(t, "queue", "estimate", "--file", path, "--all-items", "--json")
	if err != nil {
		t.Fatal(err)
	}
	decodeResults(t, out, &r)
	if r.SkippedItems != 0 || len(r.Items) != 5 || r.TotalCredits != 92 {
		t.Fatalf("--all-items = skipped %d items %d total %d", r.SkippedItems, len(r.Items), r.TotalCredits)
	}
}

func TestQueueEstimateMissingFileIsUsageError(t *testing.T) {
	testenv.Isolate(t)
	fake := runwayFake(t, 200)
	_, _, err := runCLI(t, "queue", "estimate", filepath.Join(t.TempDir(), "nope.json"), "--json")
	if err == nil || ExitCode(err) != 2 || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing file: err=%v code=%d, want usage error 2", err, ExitCode(err))
	}
	if fake.count("nzlxg")+fake.count("HTrJv") != 0 {
		t.Fatal("a missing file must fail before any network call")
	}
	_, _, err = runCLI(t, "queue", "estimate", "a.json", "b.json")
	if ExitCode(err) != 2 {
		t.Fatalf("two files: code %d", ExitCode(err))
	}
}

func TestQueueEstimateEmptyQueue(t *testing.T) {
	testenv.Isolate(t)
	runwayFake(t, 200)
	path := writeQueue(t, QueueFile{Version: 1, Items: []QueueItem{}})
	out, _, err := runCLI(t, "queue", "estimate", path, "--json")
	if err != nil {
		t.Fatal(err)
	}
	var r queueEstimateReport
	decodeResults(t, out, &r)
	if len(r.Items) != 0 || r.TotalCredits != 0 || r.Affordable == nil || !*r.Affordable || len(r.Notes) == 0 {
		t.Fatalf("empty queue report = %+v", r)
	}
}

func TestDogfoodQueueFixtureLoads(t *testing.T) {
	q, err := loadQueueFile(filepath.Join("..", "..", "testdata", "dogfood-fixtures", "queue-sample.json"))
	if err != nil {
		t.Fatal(err)
	}
	if q.ProjectID != "" || len(q.Items) != 3 {
		t.Fatalf("fixture must stay project-less with 3 items: %+v", q)
	}
	for _, it := range q.Items {
		if it.Status != QueuePending {
			t.Fatalf("fixture item %s must stay pending so queue collect never rewrites it", it.ID)
		}
	}
}
