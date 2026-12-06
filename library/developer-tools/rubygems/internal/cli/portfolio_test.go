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

// TestNovelPortfolioHelpWires smoke-tests that the portfolio command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelPortfolioHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"portfolio", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("portfolio --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "portfolio"} {
		if !strings.Contains(help, want) {
			t.Fatalf("portfolio --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestPortfolioBehaviorAndDryRunValidation(t *testing.T) {
	testenv.Isolate(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"name":"old-gem","version":"1.0.0","downloads":10,"version_created_at":"2020-01-01T00:00:00Z"},
			{"name":"undated-gem","version":"1.0.0","downloads":50,"version_created_at":""}
		]`))
	}))
	defer srv.Close()
	t.Setenv("RUBYGEMS_BASE_URL", srv.URL)

	out, _, err := runCLIForTest("portfolio", "qrush", "--stale-days", "0", "--json", "--no-cache")
	if err != nil {
		t.Fatalf("portfolio failed: %v", err)
	}
	var rep portfolioReport
	if uerr := json.Unmarshal([]byte(out), &rep); uerr != nil {
		t.Fatalf("unmarshal portfolio: %v\n%s", uerr, out)
	}
	// Undated gem has DaysSinceLastRelease == -1 and must not be counted as stale.
	if rep.GemCount != 2 || rep.StaleCount != 1 || rep.TotalDownloads != 60 {
		t.Fatalf("unexpected portfolio report: %+v", rep)
	}

	for _, args := range [][]string{
		{"portfolio", "--dry-run"},
		{"portfolio", "qrush", "--sort", "bogus", "--dry-run"},
		{"portfolio", "qrush", "--limit", "-1", "--dry-run"},
		{"portfolio", "qrush", "--stale-days", "-1", "--dry-run"},
	} {
		_, _, err := runCLIForTest(args...)
		if err == nil || ExitCode(err) != 2 {
			t.Errorf("%v err=%v exit=%d, want usage error (exit 2)", args, err, ExitCode(err))
		}
	}
}
