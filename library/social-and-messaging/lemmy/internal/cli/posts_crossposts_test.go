// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/lemmy/internal/cliutil/testenv"
)

// TestNovelPostsCrosspostsHelpWires smoke-tests that the posts crossposts command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelPostsCrosspostsHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"posts", "crossposts", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("posts crossposts --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "crossposts"} {
		if !strings.Contains(help, want) {
			t.Fatalf("posts crossposts --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestCrosspostQueryForms(t *testing.T) {
	cases := map[string][]string{
		"https://github.com/LemmyNet/lemmy/": {"https://github.com/LemmyNet/lemmy", "https://github.com/LemmyNet/lemmy/", "http://github.com/LemmyNet/lemmy", "http://github.com/LemmyNet/lemmy/"},
		"http://github.com/LemmyNet/lemmy":   {"http://github.com/LemmyNet/lemmy", "http://github.com/LemmyNet/lemmy/", "https://github.com/LemmyNet/lemmy", "https://github.com/LemmyNet/lemmy/"},
		"https://example.com/a%2Fb":          {"https://example.com/a%2Fb", "https://example.com/a%2Fb/", "http://example.com/a%2Fb", "http://example.com/a%2Fb/"},
		"https://example.com/a?b=1":          {"https://example.com/a?b=1", "https://example.com/a/?b=1", "http://example.com/a?b=1", "http://example.com/a/?b=1"},
	}
	for in, want := range cases {
		got := crosspostQueryForms(in)
		if len(got) != len(want) {
			t.Fatalf("%s: got %v want %v", in, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s: got %v want %v", in, got, want)
			}
		}
	}
}
