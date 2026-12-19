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
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/internal/cliutil/testenv"
)

// TestNovelCompareHelpWires smoke-tests that the compare command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelCompareHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"compare", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("compare --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "compare"} {
		if !strings.Contains(help, want) {
			t.Fatalf("compare --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestCompareDeadlineDuringContentsReturnsError(t *testing.T) {
	testenv.Isolate(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/rubygems/rack/versions/3.1.8.json":
			_, _ = w.Write([]byte(`{"number":"3.1.8","created_at":"2025-01-01T00:00:00Z","licenses":["MIT"]}`))
		case "/api/v2/rubygems/rack/versions/3.2.0.json":
			_, _ = w.Write([]byte(`{"number":"3.2.0","created_at":"2026-01-01T00:00:00Z","licenses":["MIT"]}`))
		default:
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	t.Setenv("RUBYGEMS_BASE_URL", srv.URL)
	t.Setenv("RUBYGEMS_MAX_RETRIES", "0")

	out, _, err := runCLIForTest("compare", "rack", "3.1.8", "3.2.0", "--timeout", "150ms", "--json", "--no-cache")
	if err == nil {
		t.Fatalf("expected error when deadline stops compare contents fetch; stdout:\n%s", out)
	}
	var rep compareReport
	if uerr := json.Unmarshal([]byte(out), &rep); uerr != nil {
		t.Fatalf("expected partial JSON compare report: %v\n%s", uerr, out)
	}
	if rep.From != "3.1.8" || rep.To != "3.2.0" || len(rep.FetchFailures) == 0 {
		t.Fatalf("unexpected partial compare report: %+v", rep)
	}
}

func TestCompareDryRunValidatesInputs(t *testing.T) {
	testenv.Isolate(t)
	for _, args := range [][]string{
		{"compare", "--dry-run"},
		{"compare", "rack", "3.1.8", "", "--dry-run"},
		{"compare", "rack", "3.1.8", "3.2.0", "--max-files", "-1", "--dry-run"},
	} {
		_, _, err := runCLIForTest(args...)
		if err == nil || ExitCode(err) != 2 {
			t.Errorf("%v err=%v exit=%d, want usage error (exit 2)", args, err, ExitCode(err))
		}
	}
}
