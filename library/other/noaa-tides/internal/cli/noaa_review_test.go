// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/other/noaa-tides/internal/client"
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
