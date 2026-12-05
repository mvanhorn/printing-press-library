// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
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
	_, scope, err := splitDatasetLocalParams(map[string]string{"domains": "data.cdc.gov", "only": "dataset", "limit": "1", "offset": "0"}, false)
	if err != nil {
		t.Fatal(err)
	}
	data, err := scope.apply(json.RawMessage("[" + localCDCChart + "," + localOtherPortal + "," + localCDCDataset + "]"))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(data); !strings.Contains(s, "xkb8-kh2a") || strings.Count(s, `"id"`) != 1 {
		t.Fatalf("limit must apply after scope filtering, got %s", s)
	}
	_, allScope, err := splitDatasetLocalParams(map[string]string{"domains": "data.cdc.gov", "only": "dataset", "limit": "1", "offset": "0"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if allScope.limit != -1 {
		t.Fatalf("fetchAll=true must leave localScope.limit unset (-1), got %d", allScope.limit)
	}
}

const (
	localNCHSDataset = `{"resource":{"id":"nchs-aaaa","name":"NCHS deaths","type":"dataset"},"metadata":{"domain":"data.cdc.gov"},"classification":{"categories":[],"tags":[],"domain_category":"National Center for Health Statistics","domain_tags":["nchs","mortality"]}}`
	localFederated   = `{"resource":{"id":"fed1-cccc","name":"Federated dataset","type":"dataset"},"metadata":{"domain":"data.cdc.gov"},"classification":{"categories":["health"],"tags":["covid"],"domain_category":"COVID-19","domain_tags":[]}}`
)

func TestDatasetsLocalSearchContextDoesNotDropRecords(t *testing.T) {
	_, scope, err := splitDatasetLocalParams(map[string]string{"domains": "data.cdc.gov", "search_context": "data.cityofchicago.org", "only": "dataset"}, false)
	if err != nil {
		t.Fatal(err)
	}
	data, err := scope.apply(json.RawMessage("[" + localCDCDataset + "]"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "xkb8-kh2a") {
		t.Fatalf("search_context must not filter records by domain, got %s", data)
	}
}

func TestDatasetsLocalCategoryUsesSearchContextFields(t *testing.T) {
	testenv.Isolate(t)
	seedLocalDatasets(t, localNCHSDataset, localFederated, localCDCDataset)
	out := runLocalDatasets(t, "--category", "national center for health statistics")
	if !strings.Contains(out, "nchs-aaaa") || strings.Contains(out, "fed1-cccc") || strings.Contains(out, "xkb8-kh2a") {
		t.Fatalf("--category with default search context must match domain_category:\n%s", out)
	}
	if tags := runLocalDatasets(t, "--tag", "NCHS"); !strings.Contains(tags, "nchs-aaaa") || strings.Contains(tags, "fed1-cccc") {
		t.Fatalf("--tag must match domain_tags case-insensitively:\n%s", tags)
	}
	_, scope, err := splitDatasetLocalParams(map[string]string{"categories": "health"}, false)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := scope.apply(json.RawMessage("[" + localNCHSDataset + "," + localFederated + "]"))
	if !strings.Contains(string(data), "fed1-cccc") || strings.Contains(string(data), "nchs-aaaa") {
		t.Fatalf("without search_context, --category must match classification.categories: %s", data)
	}
}

func TestDatasetsBadPagingIsUsageError(t *testing.T) {
	testenv.Isolate(t)
	seedLocalDatasets(t, localCDCDataset)
	for _, args := range [][]string{{"--offset", "abc"}, {"--offset", "-1"}, {"--limit", "-5"}} {
		for _, source := range []string{"local", "live"} {
			cmd := RootCmd()
			cmd.SetArgs(append([]string{"datasets", "--data-source", source, "--agent"}, args...))
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&out)
			err := cmd.Execute()
			var ce *cliError
			if err == nil || !errors.As(err, &ce) || ce.code != 2 {
				t.Fatalf("%s %v: want usage error (exit 2), got %v\n%s", source, args, err, out.String())
			}
		}
	}
	if _, _, err := splitDatasetLocalParams(map[string]string{"offset": "x"}, false); err == nil {
		t.Fatal("local params must reject a non-numeric offset")
	}
}

func closedLocalServerURL(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()
	return url
}

func seedManyCDCDatasets(t *testing.T, n int) {
	t.Helper()
	items := make([]string, 0, n+2)
	for i := 0; i < n; i++ {
		items = append(items, fmt.Sprintf(`{"resource":{"id":"ds%02d-aaaa","name":"CDC Dataset %02d","type":"dataset"},"metadata":{"domain":"data.cdc.gov"}}`, i, i))
	}
	items = append(items, localCDCChart, localOtherPortal)
	seedLocalDatasets(t, items...)
}

func parseDatasetsEnvelope(t *testing.T, raw string) (items []json.RawMessage, meta map[string]any) {
	t.Helper()
	var env struct {
		Results json.RawMessage `json:"results"`
		Meta    map[string]any  `json:"meta"`
	}
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatalf("unmarshal envelope: %v\nraw:\n%s", err, raw)
	}
	if err := json.Unmarshal(env.Results, &items); err != nil {
		t.Fatalf("unmarshal results array: %v\nraw:\n%s", err, raw)
	}
	return items, env.Meta
}

func TestDatasetsAutoFallbackAppliesCatalogScope(t *testing.T) {
	testenv.Isolate(t)
	seedLocalDatasets(t, localCDCDataset, localCDCChart, localOtherPortal, localNCHSDataset)
	t.Setenv("CDC_DATA_BASE_URL", closedLocalServerURL(t))

	cmd := RootCmd()
	cmd.SetArgs([]string{"datasets", "--agent"})
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("plain datasets auto fallback failed: %v\nstdout: %s\nstderr: %s", err, out.String(), errOut.String())
	}
	items, meta := parseDatasetsEnvelope(t, out.String())
	if meta["source"] != "local" || meta["reason"] != networkFallbackReason {
		t.Fatalf("expected local fallback provenance, got %+v", meta)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 data.cdc.gov datasets (excluding chart and other portal), got %d:\n%s", len(items), out.String())
	}
	body := out.String()
	if !strings.Contains(body, "xkb8-kh2a") || !strings.Contains(body, "nchs-aaaa") || strings.Contains(body, "cht1-aaaa") || strings.Contains(body, "oth1-bbbb") {
		t.Fatalf("unexpected auto fallback records:\n%s", body)
	}

	// Category filter works through automatic fallback too.
	cmdCat := RootCmd()
	cmdCat.SetArgs([]string{"datasets", "--category", "National Center for Health Statistics", "--agent"})
	out.Reset()
	errOut.Reset()
	cmdCat.SetOut(&out)
	cmdCat.SetErr(&errOut)
	if err := cmdCat.Execute(); err != nil {
		t.Fatalf("datasets --category auto fallback failed: %v\n%s%s", err, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "nchs-aaaa") || strings.Contains(out.String(), "xkb8-kh2a") {
		t.Fatalf("expected only nchs-aaaa from category fallback:\n%s", out.String())
	}

	// Unsupported full-text query still fails closed offline.
	cmdQ := RootCmd()
	cmdQ.SetArgs([]string{"datasets", "--query", "overdose", "--agent"})
	out.Reset()
	errOut.Reset()
	cmdQ.SetOut(&out)
	cmdQ.SetErr(&errOut)
	err := cmdQ.Execute()
	if err == nil || !strings.Contains(err.Error(), "could not apply q") {
		t.Fatalf("expected offline --query to fail closed, got err=%v\n%s", err, out.String())
	}
}

func TestDatasetsAutoLiveSendsFullCatalogParamsAndDoesNotFallbackOnHTTP500(t *testing.T) {
	testenv.Isolate(t)
	seedLocalDatasets(t, localCDCDataset)

	var seenQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"resource":{"id":"live-1111","name":"Live CDC Dataset","type":"dataset"},"metadata":{"domain":"data.cdc.gov"}}]}`))
	}))
	defer srv.Close()
	t.Setenv("CDC_DATA_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"datasets", "--agent"})
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("live auto datasets failed: %v\n%s%s", err, out.String(), errOut.String())
	}
	for _, want := range []string{"domains=data.cdc.gov", "search_context=data.cdc.gov", "only=dataset"} {
		if !strings.Contains(seenQuery, want) {
			t.Fatalf("live request missing %q in query %q", want, seenQuery)
		}
	}
	_, meta := parseDatasetsEnvelope(t, out.String())
	if meta["source"] != "live" || !strings.Contains(out.String(), "live-1111") {
		t.Fatalf("expected live result, got meta=%+v body=%s", meta, out.String())
	}
	// Verify write-through cached the live record for subsequent local read.
	if localOut := runLocalDatasets(t); !strings.Contains(localOut, "live-1111") {
		t.Fatalf("auto live read should write through to local store:\n%s", localOut)
	}

	// HTTP 500 must propagate, never fall back to local.
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream error", http.StatusInternalServerError)
	}))
	defer errSrv.Close()
	t.Setenv("CDC_DATA_BASE_URL", errSrv.URL)

	cmdErr := RootCmd()
	cmdErr.SetArgs([]string{"datasets", "--agent"})
	out.Reset()
	errOut.Reset()
	cmdErr.SetOut(&out)
	cmdErr.SetErr(&errOut)
	if err := cmdErr.Execute(); err == nil {
		t.Fatalf("expected HTTP 500 to fail without falling back to local, got stdout=%s", out.String())
	}
}

func TestDatasetsLocalAndAutoFallbackAllReturnsEveryMatchingRow(t *testing.T) {
	testenv.Isolate(t)
	seedManyCDCDatasets(t, 25)

	// Default (no --all) returns one page of 20.
	defaultItems, _ := parseDatasetsEnvelope(t, runLocalDatasets(t))
	if len(defaultItems) != 20 {
		t.Fatalf("default local datasets should return 20 rows, got %d", len(defaultItems))
	}

	// Explicit --data-source local --all returns all 25 matching datasets (excluding chart & other portal).
	allItems, meta := parseDatasetsEnvelope(t, runLocalDatasets(t, "--all"))
	if meta["source"] != "local" {
		t.Fatalf("expected local provenance, got %+v", meta)
	}
	if len(allItems) != 25 {
		t.Fatalf("datasets --data-source local --all returned %d rows, want 25", len(allItems))
	}

	// --all still respects --offset.
	offsetItems, _ := parseDatasetsEnvelope(t, runLocalDatasets(t, "--all", "--offset", "5"))
	if len(offsetItems) != 20 {
		t.Fatalf("datasets --data-source local --all --offset 5 returned %d rows, want 20", len(offsetItems))
	}

	// Auto fallback with --all also returns all 25 rows.
	t.Setenv("CDC_DATA_BASE_URL", closedLocalServerURL(t))
	cmd := RootCmd()
	cmd.SetArgs([]string{"datasets", "--all", "--agent"})
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("datasets --all auto fallback failed: %v\n%s%s", err, out.String(), errOut.String())
	}
	fbItems, fbMeta := parseDatasetsEnvelope(t, out.String())
	if fbMeta["source"] != "local" || fbMeta["reason"] != networkFallbackReason {
		t.Fatalf("expected local fallback provenance, got %+v", fbMeta)
	}
	if len(fbItems) != 25 {
		t.Fatalf("datasets --all auto fallback returned %d rows, want 25", len(fbItems))
	}
}

func TestNovelCommandsValidateInputsBeforeDryRun(t *testing.T) {
	testenv.Isolate(t)
	cases := [][]string{
		{"nndss", "--week", "abc", "--dry-run"},
		{"nndss", "--week", "0", "--dry-run"},
		{"nndss", "--limit", "-1", "--dry-run"},
		{"values", "xkb8-kh2a", "--max-columns", "-1", "--dry-run"},
		{"datasets", "with-column", "   ", "--dry-run"},
	}
	for _, args := range cases {
		cmd := RootCmd()
		cmd.SetArgs(args)
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		err := cmd.Execute()
		var ce *cliError
		if err == nil || !errors.As(err, &ce) || ce.code != 2 {
			t.Fatalf("%v: want usage error (exit 2) before dry-run, got %v\n%s", args, err, out.String())
		}
	}
}

func TestDatasetsWithColumnReadsSyncedFixtureStore(t *testing.T) {
	testenv.Isolate(t)
	seedLocalDatasets(t,
		`{"resource":{"id":"x9gk-5huc","name":"NNDSS Weekly Data","type":"dataset","columns_field_name":["states","mmwr_week","label"],"columns_datatype":["Text","Number","Text"]},"metadata":{"domain":"data.cdc.gov"},"classification":{"domain_category":"NNDSS"}}`,
	)
	cmd := RootCmd()
	cmd.SetArgs([]string{"datasets", "with-column", "mmwr_week", "--type", "number", "--agent"})
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("datasets with-column failed: %v\n%s%s", err, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "x9gk-5huc") || !strings.Contains(out.String(), "mmwr_week") {
		t.Fatalf("unexpected with-column output:\n%s", out.String())
	}
}
