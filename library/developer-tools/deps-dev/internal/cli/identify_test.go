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

// TestNovelIdentifyHelpWires smoke-tests that the identify command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelIdentifyHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"identify", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("identify --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "identify"} {
		if !strings.Contains(help, want) {
			t.Fatalf("identify --help missing %q in output:\n%s", want, help)
		}
	}
}

// Regression: a failed identify lookup must keep its error under --agent so it
// cannot read as a completed lookup with no matches.
func TestIdentifyAgentOutputKeepsFailedRowError(t *testing.T) {
	results := make([]identifyResult, 0, 6)
	for i := 0; i < 5; i++ {
		results = append(results, identifyResult{Target: "sha1:aa", HashType: "SHA1", Digest: "W4o6d2Xf4AEmHd6RVYnngvjJTR4=",
			Matches: []identifyMatch{{System: "npm", Name: "left-pad", Version: "1.3.0", Licenses: []string{"WTFPL"}, Advisories: []string{}}}})
	}
	results = append(results, identifyResult{Target: "sha1:bb", HashType: "SHA1", Error: "fetching hash SHA1: HTTP 500"})
	var out bytes.Buffer
	if err := renderIdentifyJSON(&out, results, &rootFlags{asJSON: true, agent: true, compact: true}); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, "HTTP 500") || !strings.Contains(got, "sha1:bb") {
		t.Fatalf("agent output dropped the failed lookup:\n%s", got)
	}
}
