// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"strings"
	"testing"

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
