// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/maps/nominatim/internal/cliutil/testenv"
)

// TestNovelServerDiffHelpWires smoke-tests that the server-diff command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelServerDiffHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"server-diff", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("server-diff --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "server-diff"} {
		if !strings.Contains(help, want) {
			t.Fatalf("server-diff --help missing %q in output:\n%s", want, help)
		}
	}
}

// Run from an MCP server process, server-diff refuses an --against host on
// the operator's internal network before sending anything.
func TestServerDiffMCPChildRefusesInternalAgainst(t *testing.T) {
	testenv.Isolate(t)
	t.Setenv("NOMINATIM_MCP_CHILD", "1")
	t.Setenv("NOMINATIM_BASE_URL", "http://127.0.0.1:9")
	for _, target := range []string{"http://127.0.0.1:8080", "http://169.254.169.254", "http://localhost:8080", "http://10.0.0.5"} {
		cmd := RootCmd()
		cmd.SetArgs([]string{"server-diff", "Eiffel Tower", "--against", target})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		err := cmd.Execute()
		if err == nil || !strings.Contains(err.Error(), "internal network address") {
			t.Fatalf("--against %s under MCP: err = %v, want internal-address refusal", target, err)
		}
	}
}

func TestServerDiffHiddenFromMCP(t *testing.T) {
	cmd, _, err := RootCmd().Find([]string{"server-diff"})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Annotations["mcp:hidden"] != "true" {
		t.Fatalf("server-diff must carry mcp:hidden=true so --against stays CLI-only")
	}
}
