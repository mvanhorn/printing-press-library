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

// TestNovelPlaceFindHelpWires smoke-tests that the place find command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelPlaceFindHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"place", "find", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("place find --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "find"} {
		if !strings.Contains(help, want) {
			t.Fatalf("place find --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestPlaceFindReportsTruncationAndValidatesBeforeDryRun(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/tesseract/members":
			_, _ = w.Write([]byte(`{"members":[
				{"key":"16000US01","caption":"Springfield, IL"},
				{"key":"16000US02","caption":"Springfield, MO"},
				{"key":"16000US03","caption":"Springfield, MA"},
				{"key":"16000US04","caption":"Springfield, OR"}
			]}`))
		case "/tesseract/data.jsonrecords":
			_, _ = w.Write([]byte(`{"data":[
				{"Place ID":"16000US01","Year":2023,"Population":114000},
				{"Place ID":"16000US02","Year":2023,"Population":170000},
				{"Place ID":"16000US03","Year":2023,"Population":155000},
				{"Place ID":"16000US04","Year":2023,"Population":62000}
			]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("DATAUSA_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"place", "find", "Springfield", "--level", "place", "--limit", "2", "--json", "--no-cache"})
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("place find err = %v", err)
	}
	var view placeFindView
	if err := json.Unmarshal(stdout.Bytes(), &view); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if view.TotalMatches != 4 || !view.Truncated || len(view.Matches) != 2 {
		t.Fatalf("got total=%d truncated=%v len=%d, want 4/true/2", view.TotalMatches, view.Truncated, len(view.Matches))
	}
	if !strings.Contains(view.Note, "showing 2 of 4") {
		t.Fatalf("note = %q, want truncation note", view.Note)
	}

	// Input validation must run before --dry-run short-circuits.
	cmdBad := RootCmd()
	cmdBad.SetArgs([]string{"place", "find", "Seattle", "--level", "planet", "--dry-run", "--json"})
	stdout.Reset()
	stderr.Reset()
	cmdBad.SetOut(&stdout)
	cmdBad.SetErr(&stderr)
	if err := cmdBad.Execute(); err == nil {
		t.Fatalf("expected error for invalid --level with --dry-run, got nil (out=%s)", stdout.String())
	}
}
