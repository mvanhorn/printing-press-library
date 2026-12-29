// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"bytes"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil/testenv"
)

// TestNovelQueueCollectHelpWires smoke-tests that the queue collect command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelQueueCollectHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"queue", "collect", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("queue collect --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "collect"} {
		if !strings.Contains(help, want) {
			t.Fatalf("queue collect --help missing %q in output:\n%s", want, help)
		}
	}
}

const collectProject = "4f6c2d1e-8a3b-4c5d-9e7f-1a2b3c4d5e6f"

func collectFixture(hOff time.Time) (QueueFile, []flowrpc.Media) {
	ts := func(d time.Duration) string { return hOff.Add(d).Format(time.RFC3339) }
	q := QueueFile{Version: 1, ProjectID: collectProject, Revision: 3, Items: []QueueItem{
		{ID: "shot-01", Kind: "video", Model: "macaron_cookie_t2v_8s", Count: 1, Prompt: "Slow dolly-in on a lighthouse at dusk", Status: QueueHandedOff, HandedOffAt: ts(0), WorkflowIDs: []string{}},
		{ID: "shot-02", Kind: "video", Model: "veo_3_1_lite", Count: 2, Prompt: "Aerial shot of a fishing village", Status: QueueHandedOff, HandedOffAt: ts(time.Minute), WorkflowIDs: []string{}},
		{ID: "shot-03", Kind: "video", Model: "macaron_cookie_t2v_4s", Count: 1, Prompt: "Gulls over the harbour", Status: QueueHandedOff, HandedOffAt: ts(0), WorkflowIDs: []string{}},
		{ID: "shot-04", Kind: "video", Model: "veo_3_1_lite", Count: 1, Prompt: "Not handed off yet", Status: QueuePending, WorkflowIDs: []string{}},
	}}
	media := []flowrpc.Media{
		// Older generation of shot-01's prompt: must not be claimed.
		{ID: "11111111-1111-4111-8111-111111111111", WorkflowID: "11111111-1111-4111-8111-111111111111", Kind: "video", Model: "macaron_cookie_t2v_8s", Prompt: "slow dolly-in on a lighthouse at DUSK", Status: "done", CreatedAt: ts(-3 * time.Hour)},
		{ID: "22222222-2222-4222-8222-222222222222", WorkflowID: "22222222-2222-4222-8222-222222222222", Kind: "video", Model: "macaron_cookie_t2v_8s", Prompt: "Slow dolly-in on a lighthouse  at dusk", Status: "done", CreatedAt: ts(2 * time.Minute)},
		// Prompt edited in Flow: matched by model + time.
		{ID: "33333333-3333-4333-8333-333333333333", WorkflowID: "33333333-3333-4333-8333-333333333333", Kind: "video", Model: "veo_3_1_t2v_lite", Prompt: "Aerial shot of a fishing village, golden hour", Status: "running", CreatedAt: ts(4 * time.Minute)},
		// Unrelated media after the handoff.
		{ID: "44444444-4444-4444-8444-444444444444", WorkflowID: "44444444-4444-4444-8444-444444444444", Kind: "image", Prompt: "a cat", CreatedAt: ts(5 * time.Minute)},
	}
	return q, media
}

func TestMatchQueueMedia(t *testing.T) {
	hOff := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	q, media := collectFixture(hOff)
	res, unmatched := matchQueueMedia(&q, media, collectOptions{Now: hOff.Add(2 * time.Hour), Window: 30 * time.Minute, Grace: time.Hour})
	if len(res) != 3 {
		t.Fatalf("results = %+v, want the 3 handed-off items only", res)
	}
	if res[0].Status != QueueProduced || res[0].MatchMethod != "prompt" || len(res[0].Added) != 1 || res[0].Added[0] != "22222222-2222-4222-8222-222222222222" {
		t.Fatalf("shot-01 = %+v, want the new prompt match, not the 3h-old one", res[0])
	}
	// shot-02's only match is still running: reported, not attached.
	if res[1].Status != QueueHandedOff || res[1].Outcome != "matched_not_done" || res[1].MatchMethod != "model_time" || res[1].Matched != 0 ||
		len(res[1].Added) != 0 || len(res[1].MatchedNotDone) != 1 || res[1].MatchedNotDone[0].Status != "running" || len(q.Items[1].WorkflowIDs) != 0 {
		t.Fatalf("shot-02 = %+v, want a running match reported as matched_not_done", res[1])
	}
	if res[2].Status != QueueMissing || q.Items[2].Status != QueueMissing {
		t.Fatalf("shot-03 = %+v, want missing after grace", res[2])
	}
	if q.Items[3].Status != QueuePending || len(q.Items[3].WorkflowIDs) != 0 {
		t.Fatalf("pending item was touched: %+v", q.Items[3])
	}
	if len(unmatched) != 1 || unmatched[0].ID != "44444444-4444-4444-8444-444444444444" {
		t.Fatalf("unmatched = %+v, want only the unrelated image (old generation is outside the window)", unmatched)
	}
	// Within grace nothing is marked missing.
	q2, media2 := collectFixture(hOff)
	res2, _ := matchQueueMedia(&q2, media2, collectOptions{Now: hOff.Add(10 * time.Minute), Window: 30 * time.Minute, Grace: time.Hour})
	if res2[2].Status != QueueHandedOff || !strings.Contains(res2[2].Note, "grace") {
		t.Fatalf("shot-03 within grace = %+v", res2[2])
	}
	// Running collect again attaches nothing new.
	res3, _ := matchQueueMedia(&q, media, collectOptions{Now: hOff.Add(3 * time.Hour), Window: 30 * time.Minute, Grace: time.Hour})
	for _, r := range res3 {
		if len(r.Added) != 0 {
			t.Fatalf("second collect re-attached media: %+v", r)
		}
	}
}

func TestQueueCollectWritesBackAndReports(t *testing.T) {
	testenv.Isolate(t)
	hOff := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	q, media := collectFixture(hOff)
	fake := newFakeFlow(t, func(rpcid string, in map[string]any) (int, any) {
		if rpcid == "Zzl0ze" && in["project_id"] == collectProject {
			return 200, media
		}
		return 404, map[string]any{"error": "not found"}
	})
	path := writeQueue(t, q)

	// --dry-run writes nothing and calls nothing.
	before, _ := os.ReadFile(path)
	if _, _, err := runCLI(t, "queue", "collect", path, "--dry-run", "--json"); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) || fake.count("Zzl0ze") != 0 {
		t.Fatal("--dry-run changed the file or listed media")
	}

	out, _, err := runCLI(t, "queue", "collect", path, "--agent")
	if err != nil {
		t.Fatalf("collect: %v\n%s", err, out)
	}
	var r queueCollectReport
	decodeResults(t, out, &r)
	if !r.Saved || r.Produced != 1 || r.MatchedNotDone != 1 || r.Missing != 1 || r.Pending != 1 || r.ScannedMedia != 4 || len(r.UnmatchedMedia) != 1 {
		t.Fatalf("report = %+v", r)
	}
	if r.Items[0].MatchMethod != "prompt" || r.Items[1].MatchMethod != "model_time" {
		t.Fatalf("--agent output lost match methods: %+v", r.Items)
	}
	saved, err := loadQueueFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Revision != 4 || saved.Items[0].Status != QueueProduced || saved.Items[0].WorkflowIDs[0] != "22222222-2222-4222-8222-222222222222" || saved.Items[2].Status != QueueMissing {
		t.Fatalf("saved file = %+v", saved)
	}
	// A second run finds nothing new and does not rewrite the file.
	out, _, err = runCLI(t, "queue", "collect", path, "--json")
	if err != nil {
		t.Fatal(err)
	}
	decodeResults(t, out, &r)
	if r.Saved || r.Changed {
		t.Fatalf("second run rewrote the file: %+v", r)
	}
}

func TestQueueCollectPendingOnlyNeedsNoNetwork(t *testing.T) {
	testenv.Isolate(t)
	fake := newFakeFlow(t, func(string, map[string]any) (int, any) { return 500, map[string]any{} })
	path := writeQueue(t, QueueFile{Version: 1, Items: []QueueItem{{ID: "a", Kind: "video", Model: "veo_3_1_lite", Count: 1, Prompt: "x", Status: QueuePending}}})
	out, _, err := runCLI(t, "queue", "collect", path, "--json")
	if err != nil {
		t.Fatal(err)
	}
	var r queueCollectReport
	decodeResults(t, out, &r)
	if r.Note == "" || r.Pending != 1 || r.Saved || fake.count("Zzl0ze") != 0 || r.Items == nil {
		t.Fatalf("pending-only report = %+v calls=%d", r, fake.count("Zzl0ze"))
	}
	// Handed-off items without a project id need --project.
	path2 := writeQueue(t, QueueFile{Version: 1, Items: []QueueItem{{ID: "a", Count: 1, Status: QueueHandedOff}}})
	_, _, err = runCLI(t, "queue", "collect", path2, "--json")
	if ExitCode(err) != 2 || !strings.Contains(err.Error(), "--project") {
		t.Fatalf("missing project: %v", err)
	}
	_, _, err = runCLI(t, "queue", "collect", filepath.Join(t.TempDir(), "none.json"))
	if ExitCode(err) != 2 {
		t.Fatalf("missing file exit = %d", ExitCode(err))
	}
}

func TestModelMatches(t *testing.T) {
	cases := []struct {
		item, media string
		want        bool
	}{
		{"veo_3_1_lite", "veo_3_1_t2v_lite", true},
		{"macaron_cookie", "macaron_cookie_t2v_8s", true},
		{"Veo 3.1 - Lite", "veo_3_1_i2v_lite", true},
		{"macaron_cookie_t2v_8s", "macaron_cookie_t2v_8s", true},
		{"veo_3_1_lite", "macaron_cookie_t2v_8s", false},
		{"macaron_cookie_t2v_8s", "macaron_cookie_t2v_4s", false},
		{"", "veo_3_1_t2v_lite", false},
		{"veo_3_1_lite", "", false},
	}
	for _, c := range cases {
		if got := modelMatches(c.item, c.media); got != c.want {
			t.Errorf("modelMatches(%q,%q) = %v, want %v", c.item, c.media, got, c.want)
		}
	}
}

// C2: failed, running and trashed matches never make an item produced.
func TestMatchQueueMediaClaimsOnlyFinished(t *testing.T) {
	hOff := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ts := func(d time.Duration) string { return hOff.Add(d).Format(time.RFC3339) }
	trashed := true
	q := QueueFile{Version: 1, ProjectID: collectProject, Items: []QueueItem{
		{ID: "failed", Kind: "video", Model: "m", Count: 1, Prompt: "p failed", Status: QueueHandedOff, HandedOffAt: ts(0), WorkflowIDs: []string{}},
		{ID: "trashed", Kind: "video", Model: "m", Count: 1, Prompt: "p trashed", Status: QueueHandedOff, HandedOffAt: ts(0), WorkflowIDs: []string{}},
		{ID: "image", Kind: "image", Model: "m", Count: 1, Prompt: "p image", Status: QueueHandedOff, HandedOffAt: ts(0), WorkflowIDs: []string{}},
	}}
	media := []flowrpc.Media{
		{ID: "a1111111-1111-4111-8111-111111111111", Kind: "video", Prompt: "p failed", Status: "status_7", CreatedAt: ts(time.Minute)},
		{ID: "a2222222-2222-4222-8222-222222222222", Kind: "video", Prompt: "p trashed", Status: "done", Archived: &trashed, CreatedAt: ts(time.Minute)},
		{ID: "a3333333-3333-4333-8333-333333333333", Kind: "image", Prompt: "p image", CreatedAt: ts(time.Minute)},
	}
	res, _ := matchQueueMedia(&q, media, collectOptions{Now: hOff.Add(3 * time.Hour), Window: 30 * time.Minute, Grace: time.Hour})
	want := map[string]string{"failed": "status_7", "trashed": "trashed"}
	for _, r := range res[:2] {
		if r.Outcome != "matched_not_done" || r.Status != QueueHandedOff || len(r.Added) != 0 || len(r.MatchedNotDone) != 1 || r.MatchedNotDone[0].Status != want[r.ID] {
			t.Fatalf("%s = %+v, want matched_not_done with status %s", r.ID, r, want[r.ID])
		}
	}
	if res[2].Outcome != QueueProduced || q.Items[2].Status != QueueProduced || len(q.Items[2].WorkflowIDs) != 1 {
		t.Fatalf("an image record with no status is a finished result: %+v", res[2])
	}
}

// A failed first generation must not use up the item's only output when a
// retry with the same prompt finished; the failed record is related to the
// item, so it is not reported as unmatched media either.
func TestMatchQueueMediaRetryAfterFailureIsProduced(t *testing.T) {
	hOff := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ts := func(d time.Duration) string { return hOff.Add(d).Format(time.RFC3339) }
	q := QueueFile{Version: 1, ProjectID: collectProject, Items: []QueueItem{
		{ID: "retry", Kind: "video", Model: "m", Count: 1, Prompt: "p retry", Status: QueueHandedOff, HandedOffAt: ts(0), WorkflowIDs: []string{}},
	}}
	failed := "b1111111-1111-4111-8111-111111111111"
	done := "b2222222-2222-4222-8222-222222222222"
	media := []flowrpc.Media{
		{ID: failed, Kind: "video", Model: "m", Prompt: "p retry", Status: "status_7", CreatedAt: ts(time.Minute)},
		{ID: done, Kind: "video", Model: "m", Prompt: "p retry", Status: "done", CreatedAt: ts(5 * time.Minute)},
	}
	res, unmatched := matchQueueMedia(&q, media, collectOptions{Now: hOff.Add(3 * time.Hour), Window: 30 * time.Minute, Grace: time.Hour})
	r := res[0]
	if r.Outcome != QueueProduced || len(r.Added) != 1 || r.Added[0] != done || len(r.MatchedNotDone) != 0 {
		t.Fatalf("retry = %+v, want produced with only the finished retry attached", r)
	}
	if got := q.Items[0].WorkflowIDs; len(got) != 1 || got[0] != done {
		t.Fatalf("workflow_ids = %v, want [%s]", got, done)
	}
	for _, m := range unmatched {
		if m.ID == failed {
			t.Fatalf("failed attempt of a produced item listed as unmatched: %+v", unmatched)
		}
	}
}

// L6: the live listing runs before the queue lock is taken, so another
// command can change the file meanwhile; collect then matches against the
// file as re-read under the lock and keeps that change.
func TestQueueCollectListsBeforeTakingLock(t *testing.T) {
	testenv.Isolate(t)
	hOff := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	q, media := collectFixture(hOff)
	path := writeQueue(t, q)
	var lockedDuringListing atomic.Bool
	var editErr atomic.Value
	newFakeFlow(t, func(rpcid string, in map[string]any) (int, any) {
		if rpcid != "Zzl0ze" {
			return 404, map[string]any{"error": "not found"}
		}
		ran, err := cliutil.TryWithFileLock(path, func() error {
			cur, err := loadQueueFile(path)
			if err != nil {
				return err
			}
			cur.Items[3].Prompt = "edited while collect was listing"
			return saveQueueFile(path, cur)
		})
		if err != nil {
			editErr.Store(err.Error())
		}
		lockedDuringListing.Store(!ran)
		return 200, media
	})
	out, _, err := runCLI(t, "queue", "collect", path, "--agent")
	if err != nil {
		t.Fatalf("collect: %v\n%s", err, out)
	}
	if lockedDuringListing.Load() {
		t.Fatal("collect held the queue lock during the live listing")
	}
	if e, _ := editErr.Load().(string); e != "" {
		t.Fatalf("concurrent edit failed: %s", e)
	}
	saved, err := loadQueueFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Revision != 5 || saved.Items[3].Prompt != "edited while collect was listing" || saved.Items[0].Status != QueueProduced {
		t.Fatalf("saved = rev %d, item 4 %q, item 1 %s; want rev 5 with the concurrent edit kept and shot-01 produced", saved.Revision, saved.Items[3].Prompt, saved.Items[0].Status)
	}
}

// Round 3: a satisfied item's time match must not take another item's
// prompt-matched generation that is still running.
func TestMatchQueueMediaSatisfiedItemDoesNotStealNotDone(t *testing.T) {
	base := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ts := func(d time.Duration) string { return base.Add(d).Format(time.RFC3339) }
	q := QueueFile{Version: 1, ProjectID: collectProject, Items: []QueueItem{
		{ID: "A", Kind: "video", Model: "veo_3_1_lite", Count: 1, Prompt: "lighthouse at dusk", Status: QueueHandedOff, HandedOffAt: ts(0), WorkflowIDs: []string{}},
		{ID: "B", Kind: "video", Model: "veo_3_1_lite", Count: 1, Prompt: "fishing village from above", Status: QueueHandedOff, HandedOffAt: ts(10 * time.Minute), WorkflowIDs: []string{}},
	}}
	aDone := "d1111111-1111-4111-8111-111111111111"
	bRunning := "d2222222-2222-4222-8222-222222222222"
	media := []flowrpc.Media{
		{ID: aDone, Kind: "video", Model: "veo_3_1_t2v_lite", Prompt: "lighthouse at dusk", Status: "done", CreatedAt: ts(2 * time.Minute)},
		{ID: bRunning, Kind: "video", Model: "veo_3_1_t2v_lite", Prompt: "fishing village from above", Status: "running", CreatedAt: ts(12 * time.Minute)},
	}
	res, unmatched := matchQueueMedia(&q, media, collectOptions{Now: base.Add(75 * time.Minute), Window: 30 * time.Minute, Grace: time.Hour})
	if res[0].Outcome != QueueProduced || len(res[0].Added) != 1 || res[0].Added[0] != aDone || len(res[0].MatchedNotDone) != 0 {
		t.Fatalf("A = %+v, want produced with its own clip only", res[0])
	}
	b := res[1]
	if b.Outcome != "matched_not_done" || b.Status != QueueHandedOff || q.Items[1].Status != QueueHandedOff ||
		len(b.MatchedNotDone) != 1 || b.MatchedNotDone[0].WorkflowID != bRunning || b.MatchMethod != "prompt" {
		t.Fatalf("B = %+v (saved status %s), want handed_off with its running record in matched_not_done", b, q.Items[1].Status)
	}
	if len(unmatched) != 0 {
		t.Fatalf("unmatched = %+v, want none", unmatched)
	}
}
