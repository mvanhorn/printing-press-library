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

func seedLocalDatasets(t *testing.T, items ...string) {
	t.Helper()
	dbPath := defaultDBPath("cdc-data-pp-cli")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := store.OpenWithContext(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	raws := make([]json.RawMessage, len(items))
	for i, it := range items {
		raws[i] = json.RawMessage(it)
	}
	if _, _, err := s.UpsertBatch("datasets", raws); err != nil {
		t.Fatal(err)
	}
}

func runLocalDatasets(t *testing.T, args ...string) string {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(append([]string{"datasets", "--data-source", "local", "--agent"}, args...))
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("datasets --data-source local %v failed: %v\n%s%s", args, err, out.String(), errOut.String())
	}
	return out.String()
}

const (
	localCDCDataset  = `{"resource":{"id":"xkb8-kh2a","name":"VSRR overdose","type":"dataset"},"metadata":{"domain":"data.cdc.gov"}}`
	localCDCChart    = `{"resource":{"id":"cht1-aaaa","name":"Overdose chart","type":"chart"},"metadata":{"domain":"data.cdc.gov"}}`
	localOtherPortal = `{"resource":{"id":"oth1-bbbb","name":"Chicago crimes","type":"dataset"},"metadata":{"domain":"data.cityofchicago.org"}}`
)

func TestDatasetsLocalReadAfterSync(t *testing.T) {
	testenv.Isolate(t)
	seedLocalDatasets(t, localCDCDataset)
	if out := runLocalDatasets(t); !strings.Contains(out, "xkb8-kh2a") {
		t.Fatalf("local read missing synced dataset:\n%s", out)
	}
}

func TestDatasetsLocalDefaultExcludesOtherTypes(t *testing.T) {
	testenv.Isolate(t)
	seedLocalDatasets(t, localCDCDataset, localCDCChart)
	out := runLocalDatasets(t)
	if !strings.Contains(out, "xkb8-kh2a") || strings.Contains(out, "cht1-aaaa") {
		t.Fatalf("default local read must return only datasets:\n%s", out)
	}
	if charts := runLocalDatasets(t, "--type", "chart"); !strings.Contains(charts, "cht1-aaaa") || strings.Contains(charts, "xkb8-kh2a") {
		t.Fatalf("--type chart local read must return only charts:\n%s", charts)
	}
}

func TestDatasetsLocalExcludesOtherDomains(t *testing.T) {
	testenv.Isolate(t)
	seedLocalDatasets(t, localCDCDataset, localOtherPortal)
	out := runLocalDatasets(t)
	if !strings.Contains(out, "xkb8-kh2a") || strings.Contains(out, "oth1-bbbb") {
		t.Fatalf("default local read must exclude other portals:\n%s", out)
	}
}

func TestDatasetLocalScopePagesAfterFiltering(t *testing.T) {
	_, scope := datasetLocalParams("local", map[string]string{"domains": "data.cdc.gov", "only": "dataset", "limit": "1", "offset": "0"})
	data, err := scope.apply(json.RawMessage("[" + localCDCChart + "," + localOtherPortal + "," + localCDCDataset + "]"))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(data); !strings.Contains(s, "xkb8-kh2a") || strings.Count(s, `"id"`) != 1 {
		t.Fatalf("limit must apply after scope filtering, got %s", s)
	}
	if live, scope := datasetLocalParams("auto", map[string]string{"domains": "data.cdc.gov"}); scope != nil || live["domains"] != "data.cdc.gov" {
		t.Fatalf("live reads must keep scope params")
	}
}
