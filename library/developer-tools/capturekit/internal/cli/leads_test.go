// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/internal/cliutil/testenv"
)

// TestNovelLeadsHelpWires smoke-tests that the leads command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelLeadsHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"leads", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("leads --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "leads"} {
		if !strings.Contains(help, want) {
			t.Fatalf("leads --help missing %q in output:\n%s", want, help)
		}
	}
}

// TestNovelLeadsDryRunCSVIsJSON: --csv --dry-run prints the JSON dry-run
// report, so a machine caller never gets a prose line.
func TestNovelLeadsDryRunCSVIsJSON(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"leads", "--since", "30d", "--csv", "--dry-run"})
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("leads --csv --dry-run: %v\n%s", err, errOut.String())
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("leads --csv --dry-run is not JSON: %v\n%s", err, out.String())
	}
	if got["dry_run"] != true || got["action"] != "leads" {
		t.Fatalf("unexpected dry-run report: %v", got)
	}
}
