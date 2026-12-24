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

// TestNovelLockfileCheckHelpWires smoke-tests that the lockfile check command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelLockfileCheckHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"lockfile", "check", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("lockfile check --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "check"} {
		if !strings.Contains(help, want) {
			t.Fatalf("lockfile check --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestIsRubyGemsRemote(t *testing.T) {
	cases := map[string]bool{
		"https://rubygems.org/":        true,
		"https://rubygems.org":         true,
		"http://rubygems.org/":         true,
		"https://index.rubygems.org/":  true,
		"https://gems.example.com/":    false,
		"https://rubygems.org.evil/":   false,
		"https://rubygems.org/private": false,
		"git@github.com:foo/bar.git":   false,
	}
	for remote, want := range cases {
		if got := isRubyGemsRemote(remote); got != want {
			t.Errorf("isRubyGemsRemote(%q) = %v, want %v", remote, got, want)
		}
	}
}

func TestLockfileCheckAllLookupsFailReturnsError(t *testing.T) {
	testenv.Isolate(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer srv.Close()
	t.Setenv("RUBYGEMS_BASE_URL", srv.URL)
	t.Setenv("RUBYGEMS_MAX_RETRIES", "0")

	out, _, err := runCLIForTest("lockfile", "check", "--gems", "rack@3.1.8,rake@13.0.6", "--json", "--no-cache")
	if err == nil {
		t.Fatalf("expected error when every gem lookup fails; stdout:\n%s", out)
	}
	if ExitCode(err) == 0 {
		t.Fatalf("expected non-zero exit code, got 0 for %v", err)
	}
	var rep lockfileReport
	if uerr := json.Unmarshal([]byte(out), &rep); uerr != nil {
		t.Fatalf("stdout should remain valid JSON report: %v\n%s", uerr, out)
	}
	if rep.Checked != 0 || len(rep.FetchFailures) != 2 {
		t.Fatalf("unexpected report when all lookups fail: %+v", rep)
	}
}

func TestLockfileCheckDeadlineExceededReturnsErrorWithPartialResults(t *testing.T) {
	testenv.Isolate(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/versions/rack.json":
			_, _ = w.Write([]byte(`[{"number":"3.2.0","created_at":"2026-06-01T00:00:00Z","platform":"ruby"},{"number":"3.1.8","created_at":"2025-01-01T00:00:00Z","platform":"ruby"}]`))
		case "/api/v1/versions/slow.json":
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
			_, _ = w.Write([]byte(`[]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("RUBYGEMS_BASE_URL", srv.URL)
	t.Setenv("RUBYGEMS_MAX_RETRIES", "0")

	out, _, err := runCLIForTest("lockfile", "check", "--gems", "rack@3.1.8,slow@1.0.0", "--timeout", "150ms", "--json", "--no-cache")
	if err == nil {
		t.Fatalf("expected error when deadline stops lockfile check; stdout:\n%s", out)
	}
	var rep lockfileReport
	if uerr := json.Unmarshal([]byte(out), &rep); uerr != nil {
		t.Fatalf("stdout should preserve partial JSON report: %v\n%s", uerr, out)
	}
	if rep.Checked != 1 || len(rep.Gems) != 1 || rep.Gems[0].Name != "rack" {
		t.Fatalf("partial result missing rack: %+v", rep)
	}
	if !strings.Contains(rep.Note, "stopped after 1 of 2 gems") {
		t.Fatalf("expected cancellation note, got %q", rep.Note)
	}
}

func TestLockfileCheckPartialFailureReturnsPartialSuccess(t *testing.T) {
	testenv.Isolate(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/versions/rack.json" {
			_, _ = w.Write([]byte(`[{"number":"3.2.0","created_at":"2026-06-01T00:00:00Z","platform":"ruby"},{"number":"3.1.8","created_at":"2025-01-01T00:00:00Z","platform":"ruby"}]`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	t.Setenv("RUBYGEMS_BASE_URL", srv.URL)
	t.Setenv("RUBYGEMS_MAX_RETRIES", "0")

	out, _, err := runCLIForTest("lockfile", "check", "--gems", "rack@3.1.8,missing@1.0.0", "--json", "--no-cache")
	if err != nil {
		t.Fatalf("partial success should return nil error, got %v", err)
	}
	var rep lockfileReport
	if uerr := json.Unmarshal([]byte(out), &rep); uerr != nil {
		t.Fatalf("unmarshal partial report: %v\n%s", uerr, out)
	}
	if rep.Checked != 1 || len(rep.Gems) != 1 || len(rep.FetchFailures) != 1 {
		t.Fatalf("unexpected partial report: %+v", rep)
	}
}

func TestLockfileCheckDryRunValidatesInputs(t *testing.T) {
	testenv.Isolate(t)

	for _, args := range [][]string{
		{"lockfile", "check", "--dry-run"},
		{"lockfile", "check", "--gems", "not-a-pair", "--dry-run"},
		{"lockfile", "check", "--gems", "rack@3.1.8", "--limit", "0", "--dry-run"},
		{"lockfile", "check", "--gems", "rack@3.1.8", "--stale-days", "-1", "--dry-run"},
	} {
		_, _, err := runCLIForTest(args...)
		if err == nil || ExitCode(err) != 2 {
			t.Errorf("%v err=%v exit=%d, want usage error (exit 2)", args, err, ExitCode(err))
		}
	}
}
