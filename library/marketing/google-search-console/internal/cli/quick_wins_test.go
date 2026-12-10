// Copyright 2026 Matt and contributors. Licensed under Apache-2.0. See LICENSE.

// PATCH(quick-wins-bands-query-average-not-day-rows): regression guard for
// #1640. quick-wins must report each query's totals over all of its synced
// rows and apply --position to the query's impression-weighted average
// position, not filter individual day-rows by the band.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"path/filepath"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/marketing/google-search-console/internal/store"
)

const quickWinsSite = "sc-domain:example.com"

func seedQuickWinsStore(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GOOGLE_SEARCH_CONSOLE_ACCOUNT", "")
	t.Setenv("GOOGLE_SEARCH_CONSOLE_CONFIG", filepath.Join(home, "config.toml"))
	dbPath := filepath.Join(home, "data.db")
	t.Setenv(storeDBPathEnv, dbPath)

	ctx := context.Background()
	s, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer s.Close()
	rows := []store.SearchAnalyticsRow{
		// "mixed": mostly page one. 50 impressions, weighted position
		// (5*30 + 10*10 + 12*10) / 50 = 7.4. Only 20 impressions fall on
		// day-rows inside 8-20.
		{Date: "2026-07-01", Query: "mixed", Impressions: 30, Position: 5},
		{Date: "2026-07-02", Query: "mixed", Impressions: 10, Position: 10},
		{Date: "2026-07-03", Query: "mixed", Impressions: 10, Position: 12},
		// "page2": 100 impressions, weighted position (11*40 + 9*60) / 100 = 9.8,
		// even though one day-row sits outside a 10-20 band.
		{Date: "2026-07-01", Query: "page2", Impressions: 40, Clicks: 1, Position: 11},
		{Date: "2026-07-02", Query: "page2", Impressions: 60, Clicks: 1, Position: 9},
		// "top": clearly page one.
		{Date: "2026-07-01", Query: "top", Impressions: 200, Clicks: 20, Position: 3},
	}
	for _, r := range rows {
		r.SiteURL = quickWinsSite
		if err := s.UpsertSearchAnalyticsRow(ctx, r); err != nil {
			t.Fatalf("UpsertSearchAnalyticsRow(%s %s): %v", r.Query, r.Date, err)
		}
	}
}

func runQuickWins(t *testing.T, args ...string) map[string]map[string]float64 {
	t.Helper()
	root := RootCmd()
	var out, errOut bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"quick-wins", quickWinsSite, "--json", "--min-imps", "5"}, args...))
	if err := root.Execute(); err != nil {
		t.Fatalf("quick-wins %v: %v; stderr=%q", args, err, errOut.String())
	}
	var rows []map[string]any
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatalf("quick-wins output is not a JSON array: %v\n%s", err, out.String())
	}
	got := map[string]map[string]float64{}
	for _, r := range rows {
		q, _ := r["query"].(string)
		vals := map[string]float64{}
		for _, k := range []string{"impressions", "clicks", "ctr", "avg_position"} {
			v, ok := r[k].(float64)
			if !ok {
				t.Fatalf("query %q: field %q missing or not a number in %v", q, k, r)
			}
			vals[k] = v
		}
		got[q] = vals
	}
	return got
}

func assertClose(t *testing.T, label string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("%s = %v, want %v", label, got, want)
	}
}

func TestQuickWinsUsesQueryTotalsAndWeightedPosition(t *testing.T) {
	seedQuickWinsStore(t)

	// Default band 8-20: only page2 averages inside it. mixed averages 7.4,
	// so it must not appear with a band-only subset of its impressions.
	got := runQuickWins(t)
	if _, ok := got["mixed"]; ok {
		t.Errorf("mixed averages position 7.4 and must be outside the default 8-20 band, got %v", got["mixed"])
	}
	if _, ok := got["top"]; ok {
		t.Errorf("top averages position 3 and must be outside the default band, got %v", got["top"])
	}
	page2, ok := got["page2"]
	if !ok {
		t.Fatalf("page2 missing from default quick-wins output: %v", got)
	}
	assertClose(t, "page2 impressions", page2["impressions"], 100)
	assertClose(t, "page2 clicks", page2["clicks"], 2)
	assertClose(t, "page2 ctr", page2["ctr"], 0.02)
	assertClose(t, "page2 avg_position", page2["avg_position"], 9.8)

	// A band that contains mixed's average reports its full totals.
	got = runQuickWins(t, "--position", "7-8")
	mixed, ok := got["mixed"]
	if !ok {
		t.Fatalf("mixed missing from --position 7-8 output: %v", got)
	}
	assertClose(t, "mixed impressions", mixed["impressions"], 50)
	assertClose(t, "mixed avg_position", mixed["avg_position"], 7.4)
	if len(got) != 1 {
		t.Errorf("--position 7-8 should match only mixed, got %v", got)
	}

	// page2 averages 9.8 even though one of its day-rows sits at 9.
	got = runQuickWins(t, "--position", "9.5-20")
	if _, ok := got["page2"]; !ok {
		t.Errorf("page2 (average 9.8) missing from --position 9.5-20 output: %v", got)
	}

	// --min-ctr filters on the query's total CTR.
	got = runQuickWins(t, "--position", "1-20", "--min-ctr", "0.05")
	if _, ok := got["top"]; ok {
		t.Errorf("top has CTR 0.1 and must be dropped by --min-ctr 0.05, got %v", got["top"])
	}
	if _, ok := got["page2"]; !ok {
		t.Errorf("page2 has CTR 0.02 and must survive --min-ctr 0.05, got %v", got)
	}
}
