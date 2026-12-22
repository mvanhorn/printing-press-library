// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"time"

	"bytes"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil/testenv"
)

// TestNovelSpendHelpWires smoke-tests that the spend command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelSpendHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"spend", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("spend --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "spend"} {
		if !strings.Contains(help, want) {
			t.Fatalf("spend --help missing %q in output:\n%s", want, help)
		}
	}
}

const (
	spendProjA = "4f6c2d1e-8a3b-4c5d-9e7f-1a2b3c4d5e6f"
	spendProjB = "7a8b9c0d-1e2f-4a3b-8c4d-5e6f7a8b9c0d"
)

func spendMedia(now time.Time) []flowrpc.Media {
	at := func(h int) string { return now.Add(-time.Duration(h) * time.Hour).Format(time.RFC3339) }
	return []flowrpc.Media{
		{ID: "a1", ProjectID: spendProjA, Kind: "video", Model: "macaron_cookie_t2v_8s", Prompt: "Lighthouse at dusk", Status: "done", CreatedAt: at(50)},
		{ID: "a2", ProjectID: spendProjA, Kind: "video", Model: "macaron_cookie_t2v_8s", Prompt: "lighthouse  at DUSK", Status: "done", CreatedAt: at(40)},
		{ID: "a3", ProjectID: spendProjA, Kind: "video", Model: "veo_3_1_t2v_lite", Prompt: "Harbour", Status: "missing", CreatedAt: at(30)},
		{ID: "a4", ProjectID: spendProjA, Kind: "image", Prompt: "Poster", CreatedAt: at(20)},
		{ID: "b1", ProjectID: spendProjB, Kind: "video", Model: "veo_3_1_t2v_lite", Prompt: "Lighthouse at dusk", Status: "running", CreatedAt: at(10)},
		{ID: "b2", ProjectID: spendProjB, Kind: "video", Model: "retired_model_x", Prompt: "Old", Status: "done", CreatedAt: at(5)},
	}
}

func TestRollupSpend(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	cat := newPriceCatalog(testCatalog())
	rows := rollupSpend(spendMedia(now), cat, spendOptions{By: "project", Tier: "max", Now: now, Stale: 30 * time.Minute, Titles: map[string]string{spendProjA: "Client A"}})
	if len(rows) != 2 || rows[0].Group != spendProjA {
		t.Fatalf("rows = %+v, want project A first (higher estimate)", rows)
	}
	a := rows[0]
	if a.Label != "Client A" || a.Generations != 4 || a.Done != 3 || a.FailedOrStuck != 1 || a.Rerolls != 1 || a.Images != 1 {
		t.Fatalf("project A counts = %+v", a)
	}
	if a.EstCredits != 58 || a.EstDone != 48 || a.EstFailedStuck != 10 || a.EstRerolls != 24 || a.Unpriced != 0 {
		t.Fatalf("project A estimates = %+v, want 24+24+10=58, rerolls 24", a)
	}
	b := rows[1]
	// Same prompt in another project is not a re-roll; a stuck run counts as failed/stuck.
	if b.Rerolls != 0 || b.FailedOrStuck != 1 || b.Unpriced != 1 || b.EstCredits != 10 {
		t.Fatalf("project B = %+v", b)
	}
	byModel := rollupSpend(spendMedia(now), cat, spendOptions{By: "model", Tier: "3", Now: now, Stale: 30 * time.Minute})
	got := map[string]int{}
	for _, r := range byModel {
		got[r.Group] = r.EstCredits
	}
	if got["veo_3_1_t2v_lite"] != 10 || got["macaron_cookie_t2v_8s"] != 48 || len(byModel) != 4 {
		t.Fatalf("by model tier 3 = %v", got)
	}
	byWeek := rollupSpend(spendMedia(now), cat, spendOptions{By: "week", Tier: "max", Now: now, Stale: 30 * time.Minute})
	// 2026-12-21 is a Monday: the last 10 h fall in W52, the rest in W51; weeks sort ascending.
	if len(byWeek) != 2 || byWeek[0].Group != "2026-W51" || byWeek[0].Generations != 4 || byWeek[1].Group != "2026-W52" || byWeek[1].Generations != 2 {
		t.Fatalf("by week = %+v", byWeek)
	}
	if empty := rollupSpend(nil, cat, spendOptions{By: "project"}); empty == nil || len(empty) != 0 {
		t.Fatalf("empty rollup = %#v, want []", empty)
	}
}

func TestSpendCommandCatalogSources(t *testing.T) {
	testenv.Isolate(t)
	s := seedStore(t)
	seedMedia(t, s, spendMedia(time.Now().UTC())...)
	s.Close()
	fake := newFakeFlow(t, func(rpcid string, in map[string]any) (int, any) {
		if rpcid == "HTrJv" {
			return 200, testCatalog()
		}
		return 404, map[string]any{}
	})
	// --data-source local with no cached catalog: rows, all video records unpriced, no network.
	out, _, err := runCLI(t, "spend", "--data-source", "local", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []spendRow
	decodeResults(t, out, &rows)
	if len(rows) != 2 || fake.count("HTrJv") != 0 || rows[0].Unpriced == 0 {
		t.Fatalf("local-only rows = %+v calls=%d", rows, fake.count("HTrJv"))
	}
	// Default auto: reads the live catalog once and caches it.
	out, _, err = runCLI(t, "spend", "--by", "project", "--agent")
	if err != nil {
		t.Fatal(err)
	}
	decodeResults(t, out, &rows)
	if fake.count("HTrJv") != 1 || rows[0].EstCredits != 58 || !strings.Contains(rows[0].PriceBasis, "estimate at current prices") {
		t.Fatalf("auto rows = %+v", rows)
	}
	// Second run prices from the cache, no new live call.
	if _, _, err := runCLI(t, "spend", "--json"); err != nil {
		t.Fatal(err)
	}
	if fake.count("HTrJv") != 1 {
		t.Fatalf("cached catalog not reused: %d live reads", fake.count("HTrJv"))
	}
	if _, _, err := runCLI(t, "spend", "--by", "client"); ExitCode(err) != 2 {
		t.Fatalf("bad --by exit = %d", ExitCode(err))
	}
}

func TestSpendEmptyStore(t *testing.T) {
	testenv.Isolate(t)
	out, stderr, err := runCLI(t, "spend", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != "[]" || !strings.Contains(stderr, "no local history") {
		t.Fatalf("empty spend stdout=%q stderr=%q", out, stderr)
	}
}
