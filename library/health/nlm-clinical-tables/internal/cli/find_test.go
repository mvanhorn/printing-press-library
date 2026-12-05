// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/internal/nlm"
)

// TestNovelFindHelpWires smoke-tests that the find command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelFindHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"find", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("find --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "find"} {
		if !strings.Contains(help, want) {
			t.Fatalf("find --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestPhraseFirstStablePartition(t *testing.T) {
	tbl, ok := nlm.Lookup("icd10cm")
	if !ok {
		t.Skip("icd10cm table not registered")
	}
	mk := func(code, name string) nlm.Item {
		return nlm.Item{"code": code, "name": name}
	}
	in := []nlm.Item{
		mk("E10.A2", "Type 1 diabetes mellitus, presymptomatic, Stage 2"),
		mk("E11.9", "Type 2 diabetes mellitus without complications"),
		mk("X", "Unrelated"),
		mk("E11.65", "Type 2 diabetes mellitus with hyperglycemia"),
	}
	out := phraseFirst(in, tbl, "Type 2 Diabetes")
	got := []string{}
	for _, it := range out {
		got = append(got, it.Code())
	}
	want := []string{"E11.9", "E11.65", "E10.A2", "X"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("phraseFirst order = %v, want %v", got, want)
	}
}
