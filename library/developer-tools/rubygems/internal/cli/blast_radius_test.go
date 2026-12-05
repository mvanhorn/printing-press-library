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

// TestNovelBlastRadiusHelpWires smoke-tests that the blast-radius command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelBlastRadiusHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"blast-radius", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("blast-radius --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "blast-radius"} {
		if !strings.Contains(help, want) {
			t.Fatalf("blast-radius --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestBlastRadiusAllDependentLookupsFailReturnsError(t *testing.T) {
	testenv.Isolate(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/gems/rack/reverse_dependencies.json" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`["dep-a","dep-b"]`))
			return
		}
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer srv.Close()
	t.Setenv("RUBYGEMS_BASE_URL", srv.URL)
	t.Setenv("RUBYGEMS_MAX_RETRIES", "0")

	out, _, err := runCLIForTest("blast-radius", "rack", "--max-scan", "2", "--json", "--no-cache")
	if err == nil {
		t.Fatalf("expected error when every dependent lookup fails; stdout:\n%s", out)
	}
	var rep blastReport
	if uerr := json.Unmarshal([]byte(out), &rep); uerr != nil {
		t.Fatalf("stdout should remain valid JSON report: %v\n%s", uerr, out)
	}
	if rep.ScannedDependents != 0 || len(rep.FetchFailures) != 2 {
		t.Fatalf("unexpected report when all dependent lookups fail: %+v", rep)
	}
}

func TestBlastRadiusDeadlineExceededReturnsErrorWithPartialResults(t *testing.T) {
	testenv.Isolate(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/gems/rack/reverse_dependencies.json":
			_, _ = w.Write([]byte(`["fast-dep","slow-dep"]`))
		case "/api/v1/gems/fast-dep.json":
			_, _ = w.Write([]byte(`{"name":"fast-dep","version":"1.0.0","downloads":900}`))
		case "/api/v1/gems/slow-dep.json":
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("RUBYGEMS_BASE_URL", srv.URL)
	t.Setenv("RUBYGEMS_MAX_RETRIES", "0")

	out, _, err := runCLIForTest("blast-radius", "rack", "--max-scan", "2", "--timeout", "150ms", "--json", "--no-cache")
	if err == nil {
		t.Fatalf("expected error when deadline stops blast-radius; stdout:\n%s", out)
	}
	var rep blastReport
	if uerr := json.Unmarshal([]byte(out), &rep); uerr != nil {
		t.Fatalf("stdout should preserve partial JSON report: %v\n%s", uerr, out)
	}
	if rep.ScannedDependents != 1 || len(rep.Ranked) != 1 || rep.Ranked[0].Name != "fast-dep" {
		t.Fatalf("partial result missing fast-dep: %+v", rep)
	}
	if !strings.Contains(rep.Note, "stopped after 1 of 2 lookups") {
		t.Fatalf("expected cancellation note, got %q", rep.Note)
	}
}

func TestBlastRadiusZeroDependentsSucceeds(t *testing.T) {
	testenv.Isolate(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	t.Setenv("RUBYGEMS_BASE_URL", srv.URL)

	out, _, err := runCLIForTest("blast-radius", "leaf-gem", "--json", "--no-cache")
	if err != nil {
		t.Fatalf("zero dependents should succeed, got %v", err)
	}
	var rep blastReport
	if uerr := json.Unmarshal([]byte(out), &rep); uerr != nil {
		t.Fatalf("unmarshal report: %v\n%s", uerr, out)
	}
	if rep.TotalDependents != 0 || len(rep.Ranked) != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestBlastRadiusDryRunValidatesInputs(t *testing.T) {
	testenv.Isolate(t)

	for _, args := range [][]string{
		{"blast-radius", "--dry-run"},
		{"blast-radius", "rack", "--max-scan", "0", "--dry-run"},
		{"blast-radius", "rack", "--limit", "0", "--dry-run"},
	} {
		_, _, err := runCLIForTest(args...)
		if err == nil || ExitCode(err) != 2 {
			t.Errorf("%v err=%v exit=%d, want usage error (exit 2)", args, err, ExitCode(err))
		}
	}
}
