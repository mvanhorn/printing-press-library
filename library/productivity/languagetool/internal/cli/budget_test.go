// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/lt"
)

// TestNovelBudgetHelpWires smoke-tests that the budget command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelBudgetHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"budget", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("budget --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "budget"} {
		if !strings.Contains(help, want) {
			t.Fatalf("budget --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestNovelBudgetCountsEncodedBytes(t *testing.T) {
	testenv.Isolate(t)
	dir := t.TempDir()

	zhPath := filepath.Join(dir, "zh.txt")
	zhContent := strings.Repeat("中文", 9000) // 54,000 raw UTF-8 bytes
	if err := os.WriteFile(zhPath, []byte(zhContent), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := runRoot(t, "budget", zhPath, "--json")
	if err != nil {
		t.Fatalf("budget zh: %v\n%s", err, out)
	}
	var plan lt.Budget
	if err := json.Unmarshal([]byte(out), &plan); err != nil {
		t.Fatalf("unmarshal budget: %v\n%s", err, out)
	}
	_, wantEncoded := lt.PlanFile(zhPath, zhContent, false, lt.DefaultChunkBytes)
	if plan.CheckedBytes != wantEncoded || plan.CheckedBytes <= lt.FreeTierBytesPerMinute {
		t.Fatalf("zh checked_bytes = %d, want %d (> %d)", plan.CheckedBytes, wantEncoded, lt.FreeTierBytesPerMinute)
	}
	if !plan.OverFreeTier || plan.Bottleneck != "bytes_per_minute" || plan.MinMinutes <= 1 {
		t.Fatalf("zh plan should require multi-minute byte pacing: %+v", plan)
	}

	mdPath := filepath.Join(dir, "doc.md")
	mdContent := "# Heading\n\nText with `code` and [link](https://example.com).\n"
	if err := os.WriteFile(mdPath, []byte(mdContent), 0o600); err != nil {
		t.Fatal(err)
	}
	mdOut, err := runRoot(t, "budget", mdPath, "--json")
	if err != nil {
		t.Fatalf("budget md: %v\n%s", err, mdOut)
	}
	var mdPlan lt.Budget
	if err := json.Unmarshal([]byte(mdOut), &mdPlan); err != nil {
		t.Fatalf("unmarshal md budget: %v\n%s", err, mdOut)
	}
	_, wantMDEncoded := lt.PlanFile(mdPath, mdContent, true, lt.DefaultChunkBytes)
	if mdPlan.CheckedBytes != wantMDEncoded || mdPlan.CheckedBytes <= len(mdContent) {
		t.Fatalf("md checked_bytes = %d, want %d (> raw %d)", mdPlan.CheckedBytes, wantMDEncoded, len(mdContent))
	}
}
