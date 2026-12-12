// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/other/noaa-tides/internal/cliutil/testenv"
)

// TestNovelCurrentsSlackHelpWires smoke-tests that the currents slack command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelCurrentsSlackHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"currents", "slack", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("currents slack --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "slack"} {
		if !strings.Contains(help, want) {
			t.Fatalf("currents slack --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestNovelCurrentsSlackMetricUsesUnitNeutralNextPeak(t *testing.T) {
	testenv.Isolate(t)
	var seenUnits string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenUnits = r.URL.Query().Get("units")
		w.Header().Set("Content-Type", "application/json")
		if seenUnits == "metric" {
			_, _ = w.Write([]byte(`{"current_predictions":{"units":"cm/s","cp":[
				{"Time":"2025-01-01 00:00","Velocity_Major":100.0},
				{"Time":"2025-01-01 00:06","Velocity_Major":10.0},
				{"Time":"2025-01-01 00:12","Velocity_Major":-15.0},
				{"Time":"2025-01-01 00:18","Velocity_Major":-102.89}
			]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"current_predictions":{"units":"knots","cp":[
			{"Time":"2025-01-01 00:00","Velocity_Major":2.0},
			{"Time":"2025-01-01 00:06","Velocity_Major":0.2},
			{"Time":"2025-01-01 00:12","Velocity_Major":-0.3},
			{"Time":"2025-01-01 00:18","Velocity_Major":-1.85}
		]}}`))
	}))
	defer srv.Close()
	t.Setenv("NOAA_TIDES_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"currents", "slack", "SFB1201", "--units", "metric", "--max-speed", "25", "--begin", "2025-01-01", "--days", "1", "--json"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("currents slack metric failed: %v\noutput: %s", err, out.String())
	}
	if seenUnits != "metric" {
		t.Fatalf("NOAA query units = %q, want metric", seenUnits)
	}
	raw := out.String()
	if strings.Contains(raw, "next_peak_knots") {
		t.Fatalf("metric output must not contain next_peak_knots: %s", raw)
	}
	var parsed struct {
		Units   string           `json:"units"`
		Windows []map[string]any `json:"windows"`
	}
	if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal output: %v\nraw: %s", err, raw)
	}
	if parsed.Units != "cm/s" {
		t.Fatalf("units = %q, want cm/s", parsed.Units)
	}
	if len(parsed.Windows) != 1 {
		t.Fatalf("windows = %d, want 1: %+v", len(parsed.Windows), parsed.Windows)
	}
	if got, ok := parsed.Windows[0]["next_peak"].(float64); !ok || got != -102.89 {
		t.Fatalf("next_peak = %#v, want -102.89", parsed.Windows[0]["next_peak"])
	}
	if _, hasOld := parsed.Windows[0]["next_peak_knots"]; hasOld {
		t.Fatalf("window still has next_peak_knots: %+v", parsed.Windows[0])
	}
}

func TestNovelCurrentsSlackSubordinateNullSlackVelocity(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"current_predictions":{"units":"cm/s","cp":[
			{"Time":"2025-01-01 06:15","Type":"slack","Velocity_Major":null},
			{"Time":"2025-01-01 09:30","Type":"flood","Velocity_Major":85.5}
		]}}`))
	}))
	defer srv.Close()
	t.Setenv("NOAA_TIDES_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"currents", "slack", "ACT0091", "--units", "metric", "--begin", "2025-01-01", "--days", "1", "--json"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("currents slack subordinate failed: %v", err)
	}
	var parsed slackResult
	if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if parsed.Method != "max_slack_events" || len(parsed.Windows) != 1 || parsed.Windows[0].NextPeak != 85.5 {
		t.Fatalf("unexpected subordinate result: %+v", parsed)
	}
}

func TestNovelCurrentsSlackValidatesBeforeDryRun(t *testing.T) {
	testenv.Isolate(t)
	for _, argv := range [][]string{
		{"currents", "slack", "--dry-run", "--json"},
		{"currents", "slack", "SFB1201", "--units", "bogus", "--dry-run", "--json"},
		{"currents", "slack", "SFB1201", "--max-speed", "0", "--dry-run", "--json"},
		{"currents", "slack", "SFB1201", "--bin", "-1", "--dry-run", "--json"},
		{"currents", "slack", "SFB1201", "--time-zone", "utc", "--dry-run", "--json"},
	} {
		cmd := RootCmd()
		cmd.SetArgs(argv)
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		err := cmd.Execute()
		if err == nil {
			t.Fatalf("%v: expected validation error under --dry-run, got nil (out=%s)", argv, out.String())
		}
		if ExitCode(err) != 2 {
			t.Fatalf("%v: ExitCode = %d, want 2 (err=%v)", argv, ExitCode(err), err)
		}
	}
}
