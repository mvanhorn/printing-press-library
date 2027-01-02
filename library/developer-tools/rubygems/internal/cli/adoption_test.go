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

	"github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/internal/cliutil/testenv"
)

// TestNovelAdoptionHelpWires smoke-tests that the adoption command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelAdoptionHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"adoption", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("adoption --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "adoption"} {
		if !strings.Contains(help, want) {
			t.Fatalf("adoption --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestAdoptionBehaviorAndDryRunValidation(t *testing.T) {
	testenv.Isolate(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"number":"3.2.0","created_at":"2026-01-01T00:00:00Z","downloads_count":750},
			{"number":"2.1.0","created_at":"2024-01-01T00:00:00Z","downloads_count":250}
		]`))
	}))
	defer srv.Close()
	t.Setenv("RUBYGEMS_BASE_URL", srv.URL)

	out, _, err := runCLIForTest("adoption", "rack", "--by", "major", "--json", "--no-cache")
	if err != nil {
		t.Fatalf("adoption failed: %v", err)
	}
	var rep adoptionReport
	if uerr := json.Unmarshal([]byte(out), &rep); uerr != nil {
		t.Fatalf("unmarshal adoption: %v\n%s", uerr, out)
	}
	if rep.TotalDownloads != 1000 || len(rep.Groups) != 2 || rep.Groups[0].Group != "3" || rep.Groups[0].SharePct != 75 {
		t.Fatalf("unexpected adoption report: %+v", rep)
	}

	for _, args := range [][]string{
		{"adoption", "--dry-run"},
		{"adoption", "rack", "--by", "bogus", "--dry-run"},
		{"adoption", "rack", "--limit", "-1", "--dry-run"},
	} {
		_, _, err := runCLIForTest(args...)
		if err == nil || ExitCode(err) != 2 {
			t.Errorf("%v err=%v exit=%d, want usage error (exit 2)", args, err, ExitCode(err))
		}
	}
}
