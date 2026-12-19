// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/travel/swiss-transport/internal/cliutil/testenv"
)

// TestNovelFollowHelpWires smoke-tests that the follow command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelFollowHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"follow", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("follow --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "follow"} {
		if !strings.Contains(help, want) {
			t.Fatalf("follow --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestJourneyNumber(t *testing.T) {
	cases := map[string]string{"000707": "707", "IR 55": "", "000": "000", "": ""}
	for in, want := range cases {
		if got := journeyNumber(tJourney{Name: in}); got != want {
			t.Errorf("journeyNumber(%q) = %q, want %q", in, got, want)
		}
	}
}
