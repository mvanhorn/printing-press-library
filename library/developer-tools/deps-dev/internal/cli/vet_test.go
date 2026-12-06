// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/deps-dev/internal/cliutil/testenv"
)

// TestNovelVetHelpWires smoke-tests that the vet command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelVetHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"vet", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("vet --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "vet"} {
		if !strings.Contains(help, want) {
			t.Fatalf("vet --help missing %q in output:\n%s", want, help)
		}
	}
}

// Regression: with --agent, row compaction keeps fields present on most rows
// and used to drop a lone failed row's error, making the failure invisible.
func TestVetAgentOutputKeepsFailedRowError(t *testing.T) {
	score := 7.5
	rows := make([]vetRow, 0, 6)
	for _, name := range []string{"express", "lodash", "react", "left-pad", "chalk"} {
		rows = append(rows, vetRow{System: "npm", Package: name, Version: "1.0.0", IsDefault: true, PublishedAt: "2025-01-01T00:00:00Z",
			DaysSinceRelease: 10, VersionCount: 40, ReleasesLastYear: 3, Licenses: []string{"MIT"}, Advisories: []string{},
			HasProvenance: true, Project: "github.com/x/" + name, Stars: 100, ScorecardOverall: &score})
	}
	rows = append(rows, vetRow{System: "npm", Package: "no-such-pkg-zz", Licenses: []string{}, Advisories: []string{},
		Error: "package npm/no-such-pkg-zz not found on deps.dev"})
	var out bytes.Buffer
	if err := renderVetJSON(&out, rows, &rootFlags{asJSON: true, agent: true, compact: true}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{"not found on deps.dev", "no-such-pkg-zz"} {
		if !strings.Contains(got, want) {
			t.Fatalf("agent output dropped %q from the failed row:\n%s", want, got)
		}
	}
}
