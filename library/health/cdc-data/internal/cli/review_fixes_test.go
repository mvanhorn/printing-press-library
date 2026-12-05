// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/cdc-data/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/health/cdc-data/internal/store"
)

func TestDatasetLocalParamsDropsSyncDefaults(t *testing.T) {
	in := map[string]string{"domains": "data.cdc.gov", "search_context": "data.cdc.gov", "only": "dataset", "q": "covid", "limit": "20"}
	got := datasetLocalParams("local", in)
	for _, k := range []string{"domains", "search_context", "only"} {
		if _, ok := got[k]; ok {
			t.Fatalf("local params kept default %s: %v", k, got)
		}
	}
	if got["q"] != "covid" || got["limit"] != "20" {
		t.Fatalf("local params dropped user filters: %v", got)
	}
	if live := datasetLocalParams("auto", in); live["domains"] != "data.cdc.gov" {
		t.Fatalf("live params must keep domains: %v", live)
	}
	if other := datasetLocalParams("local", map[string]string{"domains": "data.cityofchicago.org"}); other["domains"] == "" {
		t.Fatalf("non-default domain must be kept so local refuses it: %v", other)
	}
}

func covidRow(deaths any) map[string]any {
	return map[string]any{"state": "Ohio", "week_ending_date": "2026-11-01T00:00:00.000", "covid_19_deaths": deaths}
}

func TestSummarizeCovidSuppressedWindowIsNull(t *testing.T) {
	rows := []map[string]any{covidRow("12"), covidRow(nil), covidRow("10"), covidRow("11"),
		covidRow("20"), covidRow("21"), covidRow("22"), covidRow("23")}
	got := summarizeCovid("Ohio", rows, 8)
	if got.Last4CovidDeaths != nil {
		t.Fatalf("last 4 weeks total must be null with a suppressed week, got %v", *got.Last4CovidDeaths)
	}
	if got.Prior4CovidDeaths == nil || *got.Prior4CovidDeaths != 86 {
		t.Fatalf("prior 4 weeks total = %v, want 86", got.Prior4CovidDeaths)
	}
	if got.ChangePct != nil || got.SuppressedWeeks != 1 || got.Last4Suppressed != 1 || !strings.Contains(got.Note, "suppressed") {
		t.Fatalf("unexpected summary: change=%v suppressed=%d note=%q", got.ChangePct, got.SuppressedWeeks, got.Note)
	}
}

func TestSummarizeCovidCompleteWindows(t *testing.T) {
	rows := []map[string]any{covidRow("10"), covidRow("10"), covidRow("10"), covidRow("10"),
		covidRow("20"), covidRow("20"), covidRow("20"), covidRow("20")}
	got := summarizeCovid("Ohio", rows, 4)
	if got.Last4CovidDeaths == nil || *got.Last4CovidDeaths != 40 || got.ChangePct == nil || got.SuppressedWeeks != 0 || got.Note != "" {
		t.Fatalf("unexpected complete summary: %+v", got)
	}
	if len(got.Weeks) != 4 {
		t.Fatalf("weeks = %d, want 4", len(got.Weeks))
	}
}

func TestCheckRequestedColumnsRejectsTypo(t *testing.T) {
	fields := []string{"state", "indicator", "year", ":id"}
	err := checkRequestedColumns("xkb8-kh2a", map[string]bool{"indicator": true, "indictor": true}, fields)
	if err == nil {
		t.Fatal("expected an error for misspelled column")
	}
	msg := err.Error()
	if !strings.Contains(msg, `"indictor"`) || !strings.Contains(msg, "did you mean indicator") {
		t.Fatalf("error should name the column and suggest a match: %s", msg)
	}
	if err := checkRequestedColumns("xkb8-kh2a", map[string]bool{"indicator": true, "year": true}, fields); err != nil {
		t.Fatalf("valid columns rejected: %v", err)
	}
}

func TestDatasetsLocalReadAfterSync(t *testing.T) {
	testenv.Isolate(t)
	dbPath := defaultDBPath("cdc-data-pp-cli")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := store.OpenWithContext(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	item := json.RawMessage(`{"resource":{"id":"xkb8-kh2a","name":"VSRR Provisional Drug Overdose Death Counts"}}`)
	if _, _, err := s.UpsertBatch("datasets", []json.RawMessage{item}); err != nil {
		t.Fatal(err)
	}
	s.Close()

	cmd := RootCmd()
	cmd.SetArgs([]string{"datasets", "--data-source", "local", "--agent"})
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("datasets --data-source local failed after sync: %v\n%s%s", err, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "xkb8-kh2a") {
		t.Fatalf("local read missing synced dataset:\n%s", out.String())
	}
}
