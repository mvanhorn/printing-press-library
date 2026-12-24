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

// TestNovelHealthHelpWires smoke-tests that the health command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelHealthHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"health", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("health --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "health"} {
		if !strings.Contains(help, want) {
			t.Fatalf("health --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestHealthDeadlineDuringSecondaryFetchReturnsError(t *testing.T) {
	testenv.Isolate(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/gems/rack.json":
			_, _ = w.Write([]byte(`{"name":"rack","version":"3.1.8","downloads":1000,"version_downloads":100,"version_created_at":"2026-06-01T00:00:00Z","licenses":["MIT"],"source_code_uri":"https://github.com/rack/rack"}`))
		case "/api/v1/versions/rack.json":
			_, _ = w.Write([]byte(`[{"number":"3.1.8","created_at":"2026-06-01T00:00:00Z","platform":"ruby"}]`))
		case "/api/v1/gems/rack/owners.json":
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
			_, _ = w.Write([]byte(`[]`))
		default:
			_, _ = w.Write([]byte(`[]`))
		}
	}))
	defer srv.Close()
	t.Setenv("RUBYGEMS_BASE_URL", srv.URL)
	t.Setenv("RUBYGEMS_MAX_RETRIES", "0")

	out, _, err := runCLIForTest("health", "rack", "--timeout", "150ms", "--json", "--no-cache")
	if err == nil {
		t.Fatalf("expected error when deadline hits during health secondary fetch; stdout:\n%s", out)
	}
	var rep healthReport
	if uerr := json.Unmarshal([]byte(out), &rep); uerr != nil {
		t.Fatalf("expected partial JSON health report: %v\n%s", uerr, out)
	}
	if rep.Gem != "rack" || len(rep.FetchFailures) == 0 {
		t.Fatalf("unexpected partial health report: %+v", rep)
	}
}

func TestHealthDryRunValidatesInputs(t *testing.T) {
	testenv.Isolate(t)
	for _, args := range [][]string{
		{"health", "--dry-run"},
		{"health", "rack", "--stale-days", "-1", "--dry-run"},
	} {
		_, _, err := runCLIForTest(args...)
		if err == nil || ExitCode(err) != 2 {
			t.Errorf("%v err=%v exit=%d, want usage error (exit 2)", args, err, ExitCode(err))
		}
	}
}
