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

	"github.com/mvanhorn/printing-press-library/library/other/datausa/internal/cliutil/testenv"
)

// TestNovelMeasureFindHelpWires smoke-tests that the measure find command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelMeasureFindHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"measure", "find", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("measure find --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "find"} {
		if !strings.Contains(help, want) {
			t.Fatalf("measure find --help missing %q in output:\n%s", want, help)
		}
	}
}

func startFakeCubesServer(t *testing.T) *httptest.Server {
	t.Helper()
	payload := `{"cubes":[
		{"name":"cube_a","annotations":{"dataset_name":"ACS 5","table_id":"B01001"},"measures":[{"name":"Population"}],"dimensions":[{"name":"Geography","hierarchies":[{"levels":[{"name":"State"},{"name":"County"}]}]}]},
		{"name":"cube_b","annotations":{"dataset_name":"ACS 5","table_id":"B01002"},"measures":[{"name":"Population Growth"}],"dimensions":[{"name":"Geography","hierarchies":[{"levels":[{"name":"State"}]}]}]},
		{"name":"cube_c","annotations":{"dataset_name":"ACS 5","table_id":"B01003"},"measures":[{"name":"Population Density"}],"dimensions":[{"name":"Geography","hierarchies":[{"levels":[{"name":"County"}]}]}]},
		{"name":"cube_d","annotations":{"dataset_name":"ACS 5","table_id":"B01004"},"measures":[{"name":"Population Under 18"}],"dimensions":[{"name":"Geography","hierarchies":[{"levels":[{"name":"Place"}]}]}]},
		{"name":"cube_e","annotations":{"dataset_name":"ACS 5","table_id":"B01005"},"measures":[{"name":"Population Over 65"}],"dimensions":[{"name":"Geography","hierarchies":[{"levels":[{"name":"State"}]}]}]}
	]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tesseract/cubes" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(payload))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestMeasureFindReportsTotalMatchesAndTruncation(t *testing.T) {
	testenv.Isolate(t)
	srv := startFakeCubesServer(t)
	t.Setenv("DATAUSA_BASE_URL", srv.URL)

	// Truncated JSON mode reports total_matches, truncated=true, and note.
	cmd := RootCmd()
	cmd.SetArgs([]string{"measure", "find", "population", "--limit", "2", "--json", "--no-cache"})
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("measure find --json err = %v", err)
	}
	var view measureFindView
	if err := json.Unmarshal(stdout.Bytes(), &view); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if view.TotalMatches != 5 || !view.Truncated || len(view.Matches) != 2 {
		t.Fatalf("got total=%d truncated=%v len=%d, want 5/true/2", view.TotalMatches, view.Truncated, len(view.Matches))
	}
	if !strings.Contains(view.Note, "showing 2 of 5") {
		t.Fatalf("note = %q, want truncation details", view.Note)
	}

	// Compact --agent mode preserves total_matches, truncated, and note.
	cmdAgent := RootCmd()
	cmdAgent.SetArgs([]string{"measure", "find", "population", "--limit", "2", "--agent", "--no-cache"})
	stdout.Reset()
	stderr.Reset()
	cmdAgent.SetOut(&stdout)
	cmdAgent.SetErr(&stderr)
	if err := cmdAgent.Execute(); err != nil {
		t.Fatalf("measure find --agent err = %v", err)
	}
	var agentEnv struct {
		Results map[string]any `json:"results"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &agentEnv); err != nil {
		t.Fatalf("unmarshal agent json: %v\n%s", err, stdout.String())
	}
	if agentEnv.Results["total_matches"] != float64(5) || agentEnv.Results["truncated"] != true {
		t.Fatalf("agent results lost truncation fields: %v", agentEnv.Results)
	}

	// --csv keeps pure CSV on stdout and warns about truncation on stderr.
	cmdCSV := RootCmd()
	cmdCSV.SetArgs([]string{"measure", "find", "population", "--limit", "2", "--csv", "--no-cache"})
	stdout.Reset()
	stderr.Reset()
	cmdCSV.SetOut(&stdout)
	cmdCSV.SetErr(&stderr)
	if err := cmdCSV.Execute(); err != nil {
		t.Fatalf("measure find --csv err = %v", err)
	}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("csv stdout lines = %d, want header + 2 rows:\n%s", len(lines), stdout.String())
	}
	if !strings.Contains(stderr.String(), "showing 2 of 5") {
		t.Fatalf("csv stderr missing truncation warning: %q", stderr.String())
	}

	// Full match set reports total_matches == len(matches) and truncated=false.
	cmdAll := RootCmd()
	cmdAll.SetArgs([]string{"measure", "find", "population", "--limit", "10", "--json", "--no-cache"})
	stdout.Reset()
	stderr.Reset()
	cmdAll.SetOut(&stdout)
	cmdAll.SetErr(&stderr)
	if err := cmdAll.Execute(); err != nil {
		t.Fatalf("measure find all err = %v", err)
	}
	var full measureFindView
	if err := json.Unmarshal(stdout.Bytes(), &full); err != nil {
		t.Fatalf("unmarshal full json: %v", err)
	}
	if full.TotalMatches != 5 || full.Truncated || len(full.Matches) != 5 {
		t.Fatalf("full got total=%d truncated=%v len=%d, want 5/false/5", full.TotalMatches, full.Truncated, len(full.Matches))
	}
}

func TestMeasureFindValidatesInputBeforeDryRun(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"measure", "find", "population", "--limit", "0", "--dry-run", "--json"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err == nil {
		t.Fatalf("expected validation error for --limit 0 with --dry-run, got nil (out=%s)", out.String())
	}
}
