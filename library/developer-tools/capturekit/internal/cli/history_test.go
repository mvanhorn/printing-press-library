// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/cliutil/testenv"
)

// TestNovelHistoryHelpWires smoke-tests that the history command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelHistoryHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"history", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("history --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "history"} {
		if !strings.Contains(help, want) {
			t.Fatalf("history --help missing %q in output:\n%s", want, help)
		}
	}
}

// TestNovelHistoryRejectsInvalidTarget: a word that is neither a URL nor a
// dotted host is a usage error (exit 2), not an empty timeline.
func TestNovelHistoryRejectsInvalidTarget(t *testing.T) {
	testenv.Isolate(t)
	for _, arg := range []string{"__printing_press_invalid__", "not a host", "ftp://capturekit.dev"} {
		cmd := RootCmd()
		cmd.SetArgs([]string{"history", arg, "--json"})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		err := cmd.Execute()
		if err == nil {
			t.Fatalf("history %q: want a usage error, got success:\n%s", arg, out.String())
		}
		if code := ExitCode(err); code != 2 {
			t.Fatalf("history %q: exit code = %d, want 2 (%v)", arg, code, err)
		}
	}
	for arg, wantHost := range map[string]bool{"capturekit.dev": true, "https://capturekit.dev/pricing": false, "capturekit.dev/pricing": false} {
		pageURL, host := historyTarget(arg)
		if pageURL == "" && host == "" {
			t.Fatalf("historyTarget(%q) rejected a valid target", arg)
		}
		if (host != "") != wantHost {
			t.Fatalf("historyTarget(%q) = (%q, %q), host wanted: %v", arg, pageURL, host, wantHost)
		}
	}
}
