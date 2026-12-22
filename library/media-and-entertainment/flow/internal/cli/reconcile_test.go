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

// TestNovelReconcileHelpWires smoke-tests that the reconcile command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelReconcileHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"reconcile", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("reconcile --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "reconcile"} {
		if !strings.Contains(help, want) {
			t.Fatalf("reconcile --help missing %q in output:\n%s", want, help)
		}
	}
}

func recSnap(at time.Time, bal int, refresh string) CreditSnapshot {
	return CreditSnapshot{Balance: bal, RefreshAt: refresh, CapturedAt: at.Format(time.RFC3339Nano)}
}

func TestReconcileGenerations(t *testing.T) {
	base := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	now := base.Add(24 * time.Hour)
	ref := "2026-12-22T18:00:00Z"
	at := func(d time.Duration) string { return base.Add(d).Format(time.RFC3339) }
	cat := newPriceCatalog(testCatalog())
	opts := reconcileOptions{Now: now, Stale: 30 * time.Minute, MaxGap: 6 * time.Hour, Tier: "max"}
	cases := []struct {
		name    string
		media   []flowrpc.Media
		snaps   []CreditSnapshot
		cat     *priceCatalog
		charged string
		reason  string
	}{
		{"charged: drop equals price",
			[]flowrpc.Media{{ID: "m1", Model: "macaron_cookie_t2v_8s", Kind: "video", Status: "status_7", CreatedAt: at(time.Hour)}},
			[]CreditSnapshot{recSnap(base, 50, ref), recSnap(base.Add(2*time.Hour), 26, ref)}, cat, "yes", ">= this generation's price 24"},
		{"not charged: balance unchanged",
			[]flowrpc.Media{{ID: "m1", Model: "macaron_cookie_t2v_8s", Kind: "video", Status: "missing", CreatedAt: at(time.Hour)}},
			[]CreditSnapshot{recSnap(base, 50, ref), recSnap(base.Add(2*time.Hour), 50, ref)}, cat, "no", "did not drop"},
		{"explained by another generation",
			[]flowrpc.Media{
				{ID: "m1", Model: "macaron_cookie_t2v_8s", Kind: "video", Status: "missing", CreatedAt: at(time.Hour)},
				{ID: "m2", Model: "veo_3_1_t2v_lite", Kind: "video", Status: "done", CreatedAt: at(90 * time.Minute)}},
			[]CreditSnapshot{recSnap(base, 50, ref), recSnap(base.Add(2*time.Hour), 40, ref)}, cat, "no", "fully explained"},
		{"no snapshot after",
			[]flowrpc.Media{{ID: "m1", Model: "macaron_cookie_t2v_8s", Kind: "video", Status: "missing", CreatedAt: at(time.Hour)}},
			[]CreditSnapshot{recSnap(base, 50, ref)}, cat, "maybe", "no balance snapshot after"},
		{"refresh in gap",
			[]flowrpc.Media{{ID: "m1", Model: "macaron_cookie_t2v_8s", Kind: "video", Status: "missing", CreatedAt: at(time.Hour)}},
			[]CreditSnapshot{recSnap(base, 50, "2026-12-20T10:30:00Z"), recSnap(base.Add(2*time.Hour), 26, "2026-12-21T10:30:00Z")}, cat, "maybe", "refresh"},
		{"too sparse",
			[]flowrpc.Media{{ID: "m1", Model: "macaron_cookie_t2v_8s", Kind: "video", Status: "missing", CreatedAt: at(time.Hour)}},
			[]CreditSnapshot{recSnap(base, 50, ref), recSnap(base.Add(10*time.Hour), 26, ref)}, cat, "maybe", "too sparse"},
		{"price unknown without catalog",
			[]flowrpc.Media{{ID: "m1", Model: "macaron_cookie_t2v_8s", Kind: "video", Status: "missing", CreatedAt: at(time.Hour)}},
			[]CreditSnapshot{recSnap(base, 50, ref), recSnap(base.Add(2*time.Hour), 26, ref)}, nil, "maybe", "not in the cached catalog"},
		{"partial drop",
			[]flowrpc.Media{{ID: "m1", Model: "macaron_cookie_t2v_8s", Kind: "video", Status: "missing", CreatedAt: at(time.Hour)}},
			[]CreditSnapshot{recSnap(base, 50, ref), recSnap(base.Add(2*time.Hour), 40, ref)}, cat, "maybe", "less than this generation's price"},
		{"later refund downgrades yes",
			[]flowrpc.Media{{ID: "m1", Model: "macaron_cookie_t2v_8s", Kind: "video", Status: "missing", CreatedAt: at(time.Hour)}},
			[]CreditSnapshot{recSnap(base, 50, ref), recSnap(base.Add(2*time.Hour), 26, ref), recSnap(base.Add(5*time.Hour), 50, ref)}, cat, "maybe", "possibly a refund"},
		{"stuck in flight",
			[]flowrpc.Media{{ID: "m1", Model: "veo_3_1_t2v_lite", Kind: "video", Status: "running", CreatedAt: at(time.Hour)}},
			[]CreditSnapshot{recSnap(base, 50, ref), recSnap(base.Add(2*time.Hour), 40, ref)}, cat, "yes", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rows := reconcileGenerations(c.media, c.snaps, c.cat, opts)
			if len(rows) != 1 {
				t.Fatalf("rows = %+v, want exactly the failed/stuck one", rows)
			}
			if rows[0].Charged != c.charged || !strings.Contains(rows[0].Reason, c.reason) {
				t.Fatalf("verdict = %s (%s), want %s containing %q", rows[0].Charged, rows[0].Reason, c.charged, c.reason)
			}
		})
	}
	// Done and recent in-flight generations are not audited.
	none := reconcileGenerations([]flowrpc.Media{
		{ID: "ok", Model: "veo_3_1_t2v_lite", Status: "done", CreatedAt: at(time.Hour)},
		{ID: "fresh", Model: "veo_3_1_t2v_lite", Status: "running", CreatedAt: now.Add(-5 * time.Minute).Format(time.RFC3339)},
	}, []CreditSnapshot{recSnap(base, 50, ref)}, cat, opts)
	if len(none) != 0 {
		t.Fatalf("audited healthy generations: %+v", none)
	}
	ev := reconcileGenerations(cases[0].media, cases[0].snaps, cat, opts)[0].Evidence
	if ev.Before == nil || ev.Before.Balance != 50 || ev.After.Balance != 26 || *ev.Delta != 24 || ev.Gap != "2h0m" {
		t.Fatalf("evidence = %+v", ev)
	}
}

func TestReconcileCommandFromLocalStore(t *testing.T) {
	testenv.Isolate(t)
	s := seedStore(t)
	now := time.Now().UTC()
	ref := now.Add(20 * time.Hour).Format(time.RFC3339)
	for _, sn := range []CreditSnapshot{recSnap(now.Add(-3*time.Hour), 50, ref), recSnap(now.Add(-time.Hour), 26, ref)} {
		b, _ := json.Marshal(sn)
		if err := s.Upsert(creditSnapshotType, sn.CapturedAt, b); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := json.Marshal(catalogSnapshot{CapturedAt: now.Format(time.RFC3339), Models: testCatalog()})
	if err := s.Upsert(catalogSnapshotType, catalogSnapshotID, b); err != nil {
		t.Fatal(err)
	}
	seedMedia(t, s,
		flowrpc.Media{ID: "ffffffff-6666-4666-8666-666666666666", WorkflowID: "ffffffff-6666-4666-8666-666666666666", Kind: "video", Model: "macaron_cookie_t2v_8s", Status: "status_9", StatusCode: 9, CreatedAt: now.Add(-2 * time.Hour).Format(time.RFC3339)},
		flowrpc.Media{ID: "abababab-7777-4777-8777-777777777777", Kind: "video", Model: "macaron_cookie_t2v_8s", Status: "done", CreatedAt: now.Add(-30 * time.Hour).Format(time.RFC3339)},
		flowrpc.Media{ID: "cdcdcdcd-8888-4888-8888-888888888888", Kind: "video", Model: "macaron_cookie_t2v_8s", Status: "missing", CreatedAt: now.Add(-10 * 24 * time.Hour).Format(time.RFC3339)},
	)
	s.Close()
	out, _, err := runCLI(t, "reconcile", "--since", "7d", "--agent")
	if err != nil {
		t.Fatal(err)
	}
	var rows []reconcileRow
	decodeResults(t, out, &rows)
	if len(rows) != 1 || rows[0].WorkflowID != "ffffffff-6666-4666-8666-666666666666" || rows[0].Charged != "yes" || *rows[0].Price != 24 {
		t.Fatalf("rows = %+v, want the one failed generation in the window charged yes", rows)
	}
	// The --data-source live is rejected for a local command.
	if _, _, err := runCLI(t, "reconcile", "--data-source", "live"); err == nil {
		t.Fatal("reconcile is local-only; --data-source live must be rejected")
	}
}

func TestReconcileEmptyStore(t *testing.T) {
	testenv.Isolate(t)
	out, stderr, err := runCLI(t, "reconcile", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != "[]" || !strings.Contains(stderr, "no local history") {
		t.Fatalf("empty reconcile stdout=%q stderr=%q", out, stderr)
	}
	if _, _, err := runCLI(t, "reconcile", "--since", "lately"); ExitCode(err) != 2 {
		t.Fatalf("bad --since exit = %d", ExitCode(err))
	}
}
