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
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/other/noaa-tides/internal/client"
	"github.com/mvanhorn/printing-press-library/library/other/noaa-tides/internal/cliutil/testenv"
)

func TestCompactKeepsTideTimesAndHeights(t *testing.T) {
	data := json.RawMessage(`[{"t":"2026-12-05 03:12","v":"5.123","type":"H"},{"t":"2026-12-05 09:40","v":"-0.410","type":"L"}]`)
	out := compactFieldsKeep(data, noaaRowCompactKeep, map[string]bool{"type": true})
	var rows []map[string]any
	if err := json.Unmarshal(out, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d", len(rows))
	}
	for _, k := range []string{"t", "v", "type"} {
		if _, ok := rows[0][k]; !ok {
			t.Errorf("compact output dropped %q: %s", k, out)
		}
	}
}

func TestComputeSlackWindowsZeroCrossingBetweenFastSamples(t *testing.T) {
	rows := []currentRow{
		{Time: "2026-12-05 10:00", velocityValue: 0.10},
		{Time: "2026-12-05 10:06", velocityValue: -0.10},
		{Time: "2026-12-05 10:12", velocityValue: -0.80},
	}
	w := computeSlackWindows(rows, 0.01)
	if len(w) != 1 {
		t.Fatalf("windows = %d, want 1: %+v", len(w), w)
	}
	if w[0].Next != "ebb" {
		t.Errorf("next = %q, want ebb", w[0].Next)
	}
	if w[0].Start > "2026-12-05 10:03" || w[0].End < "2026-12-05 10:03" {
		t.Errorf("window %s..%s does not contain the 10:03 zero crossing", w[0].Start, w[0].End)
	}
	if w[0].NextPeak != -0.8 {
		t.Errorf("next peak = %v, want -0.8", w[0].NextPeak)
	}
}

func TestConditionsFailureClassification(t *testing.T) {
	notOffered := &client.APIError{StatusCode: 404, Body: "No data was found"}
	if !isNoaaNoData(notOffered) {
		t.Error("NOAA no-data must stay the soft unavailable case")
	}
	for _, err := range []error{
		&client.APIError{StatusCode: 503, Body: "unavailable"},
		context.DeadlineExceeded,
		fmt.Errorf("dial tcp: connection refused"),
	} {
		if isNoaaNoData(err) {
			t.Errorf("%v treated as not offered", err)
		}
		exit := conditionsExit(err)
		var ce *cliError
		if exit == nil || !errors.As(exit, &ce) || ce.code == 0 {
			t.Errorf("%v: conditionsExit = %v, want non-zero exit", err, exit)
		}
	}
	if conditionsExit(nil) != nil {
		t.Error("no failure must exit 0")
	}
}

func TestLocalResourceIDStripsJSONSuffix(t *testing.T) {
	cases := map[string]string{
		"/mdapi/prod/webapi/stations/9414290.json": "9414290",
		"/mdapi/prod/webapi/stations/9414290":      "9414290",
		"stations/TEC4469.json/":                   "TEC4469",
	}
	for in, want := range cases {
		if got := localResourceID(in); got != want {
			t.Errorf("localResourceID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCatalogStoreHonoursNoLocalData(t *testing.T) {
	flags := &rootFlags{}
	t.Setenv(noLocalDataEnvVar, "1")
	if catalogStoreEnabled(flags) {
		t.Error("catalog store must stay closed when NOAA_TIDES_NO_LOCAL_DATA=1")
	}
	t.Setenv(noLocalDataEnvVar, "")
	if !catalogStoreEnabled(flags) {
		t.Error("catalog store should be enabled by default")
	}
	flags.dryRun = true
	if catalogStoreEnabled(flags) {
		t.Error("dry run must not open the store")
	}
}

func TestSlackNextPeakStopsAtSignChange(t *testing.T) {
	rows := []currentRow{
		{Time: "2026-12-05 10:00", velocityValue: 0.10},
		{Time: "2026-12-05 10:06", velocityValue: -0.20},
		{Time: "2026-12-05 10:12", velocityValue: 0.90},
	}
	w := computeSlackWindows(rows, 0.01)
	if len(w) != 2 {
		t.Fatalf("windows = %d, want 2: %+v", len(w), w)
	}
	if w[0].Next != "ebb" || w[0].NextPeak != -0.2 {
		t.Errorf("first window next=%s peak=%v, want ebb -0.2", w[0].Next, w[0].NextPeak)
	}
	if w[1].Next != "flood" || w[1].NextPeak != 0.9 {
		t.Errorf("second window next=%s peak=%v, want flood 0.9", w[1].Next, w[1].NextPeak)
	}
}

func TestConditionsStatusLinesExplainMissingProducts(t *testing.T) {
	res := conditionsResult{
		Unavailable: map[string]string{"water_temperature": "No data was found"},
		Failed:      map[string]string{"predictions": "context deadline exceeded"},
	}
	out := ""
	for _, l := range conditionsStatusLines(res) {
		out += l + "\n"
	}
	if !strings.Contains(out, "water_temperature") || !strings.Contains(out, "not offered") {
		t.Errorf("unavailable product not explained: %q", out)
	}
	if !strings.Contains(out, "predictions") || !strings.Contains(out, "FAILED") {
		t.Errorf("failed product not explained: %q", out)
	}
}

func TestDataWaterLevelLiveOnly(t *testing.T) {
	testenv.Isolate(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"metadata":{"id":"9414290","name":"San Francisco"},"data":[{"t":"2026-12-05 12:00","v":"4.210","s":"0.012","f":"0,0,0,0","q":"p"}]}`))
	}))
	defer srv.Close()
	t.Setenv("NOAA_TIDES_BASE_URL", srv.URL)

	// Default (--data-source auto) reads live and must not write pp:params rows
	// into the SQLite data partition.
	cmd := RootCmd()
	cmd.SetArgs([]string{"data", "water-level", "9414290", "--date", "latest", "--json"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("live water-level failed: %v\nout: %s", err, out.String())
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 live HTTP call, got %d", hits.Load())
	}
	if db, err := openStoreForRead(context.Background(), "noaa-tides-pp-cli"); err != nil {
		t.Fatalf("openStoreForRead: %v", err)
	} else if db != nil {
		defer db.Close()
		if n, err := db.Count("data"); err != nil {
			t.Fatalf("Count(data): %v", err)
		} else if n != 0 {
			t.Fatalf("live-only data command wrote %d rows to SQLite data table", n)
		}
	}

	// Repeating with --data-source local must fail cleanly as live-only without
	// hitting the network or looking up a bogus "datagetter" ID.
	for _, argv := range [][]string{
		{"data", "water-level", "9414290", "--date", "latest", "--data-source", "local", "--json"},
		{"data", "predictions", "9414290", "--date", "today", "--data-source", "local", "--json"},
	} {
		cmd = RootCmd()
		cmd.SetArgs(argv)
		out.Reset()
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		err := cmd.Execute()
		if err == nil {
			t.Fatalf("%v: expected error for --data-source local, got nil", argv)
		}
		if !strings.Contains(err.Error(), "no local data source") {
			t.Fatalf("%v: err = %q, want 'no local data source'", argv, err.Error())
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("--data-source local must not call the network; hits = %d", hits.Load())
	}
}

func TestLoadStationCatalogLiveBypassesStore(t *testing.T) {
	testenv.Isolate(t)
	if catalogStoreEnabled(&rootFlags{dataSource: "live"}) {
		t.Fatal("catalogStoreEnabled must be false for --data-source live")
	}
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"stations":[{"id":"9414290","name":"San Francisco","state":"CA","lat":37.8063,"lng":-122.4659}]}`))
	}))
	defer srv.Close()
	t.Setenv("NOAA_TIDES_BASE_URL", srv.URL)

	run := func(extra ...string) stationsNearResult {
		t.Helper()
		args := append([]string{"stations", "near", "--lat", "37.81", "--lon", "-122.47", "--type", "waterlevels", "--json"}, extra...)
		cmd := RootCmd()
		cmd.SetArgs(args)
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("%v failed: %v\nout: %s", args, err, out.String())
		}
		var res stationsNearResult
		if err := json.Unmarshal(out.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal %v: %v\nraw: %s", args, err, out.String())
		}
		return res
	}

	first := run()
	if first.CatalogSource != "live" || hits.Load() != 1 {
		t.Fatalf("first call: source=%q hits=%d, want live/1", first.CatalogSource, hits.Load())
	}
	second := run()
	if second.CatalogSource != "local" || hits.Load() != 1 {
		t.Fatalf("second auto call: source=%q hits=%d, want local/1", second.CatalogSource, hits.Load())
	}
	third := run("--data-source", "live")
	if third.CatalogSource != "live" || hits.Load() != 2 {
		t.Fatalf("--data-source live call must bypass store: source=%q hits=%d, want live/2", third.CatalogSource, hits.Load())
	}
}

func TestNovelCommandsValidateBeforeDryRun(t *testing.T) {
	testenv.Isolate(t)
	badCases := [][]string{
		{"tides", "near", "--lat", "37.81", "--lon", "-122.47", "--units", "bogus", "--dry-run", "--json"},
		{"tides", "window", "9414290", "--below", "1", "--datum", "BOGUS", "--dry-run", "--json"},
		{"surge", "9414290", "--begin", "2025-01-10", "--end", "2025-01-01", "--dry-run", "--json"},
		{"conditions", "9414290", "--time-zone", "utc", "--dry-run", "--json"},
		{"flood", "outlook", "9414290", "--within", "-1", "--dry-run", "--json"},
		{"stations", "near", "--lat", "37.81", "--lon", "-122.47", "--type", "nope", "--dry-run", "--json"},
		{"stations", "find", "sf", "--type", "nope", "--dry-run", "--json"},
	}
	for _, argv := range badCases {
		cmd := RootCmd()
		cmd.SetArgs(argv)
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		err := cmd.Execute()
		if err == nil {
			t.Fatalf("%v: expected validation error before --dry-run, got nil (out=%s)", argv, out.String())
		}
		if ExitCode(err) != 2 {
			t.Fatalf("%v: ExitCode = %d, want 2 (err=%v)", argv, ExitCode(err), err)
		}
	}

	goodCases := [][]string{
		{"tides", "near", "--lat", "37.81", "--lon", "-122.47", "--dry-run", "--json"},
		{"tides", "window", "9414290", "--below", "1", "--dry-run", "--json"},
		{"surge", "9414290", "--begin", "2025-01-01", "--end", "2025-01-02", "--dry-run", "--json"},
		{"conditions", "9414290", "--dry-run", "--json"},
		{"flood", "outlook", "9414290", "--dry-run", "--json"},
		{"stations", "near", "--lat", "37.81", "--lon", "-122.47", "--dry-run", "--json"},
		{"stations", "find", "sf", "--dry-run", "--json"},
	}
	for _, argv := range goodCases {
		cmd := RootCmd()
		cmd.SetArgs(argv)
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("%v: valid dry-run failed: %v (out=%s)", argv, err, out.String())
		}
	}
}

func TestFloodOutlookNoThresholds(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	t.Setenv("NOAA_TIDES_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"flood", "outlook", "9414290", "--json"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("flood outlook failed: %v", err)
	}
	var res floodOutlookResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if res.Note == "" || len(res.Highs) != 0 {
		t.Fatalf("unexpected empty-threshold result: %+v", res)
	}
}
