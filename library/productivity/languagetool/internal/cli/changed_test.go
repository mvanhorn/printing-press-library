// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// cli-printing-press: novel-scaffold-test
// Novel command scaffold tests. Keep the wiring smoke test and add behavior cases as needed.

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/cliutil/testenv"
)

// TestNovelChangedHelpWires smoke-tests that the changed command
// resolves at runtime and renders useful --help output. Catches wiring
// regressions (missing AddCommand, panicking RunE on --help, etc.) before
// review. Keep this smoke test when adding behavior-specific cases.
func TestNovelChangedHelpWires(t *testing.T) {
	testenv.Isolate(t)
	cmd := RootCmd()
	cmd.SetArgs([]string{"changed", "--help"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("changed --help error = %v (novel command not wired correctly?)", err)
	}
	help := out.String()
	for _, want := range []string{"Usage:", "changed", "unstaged edits only"} {
		if !strings.Contains(help, want) {
			t.Fatalf("changed --help missing %q in output:\n%s", want, help)
		}
	}
}

func TestNovelChangedDefaultVsStagedVsBaseHead(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	testenv.Isolate(t)
	fakeLT(t)

	repo := t.TempDir()
	gitRun(t, repo, "init", "-q")
	if err := os.WriteFile(filepath.Join(repo, "staged.md"), []byte("Initial staged.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "unstaged.md"), []byte("Initial unstaged.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-q", "-m", "init")

	// Stage one file and leave another modified only in the working tree.
	if err := os.WriteFile(filepath.Join(repo, "staged.md"), []byte("Initial staged.\nAdded staged line.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "add", "staged.md")
	if err := os.WriteFile(filepath.Join(repo, "unstaged.md"), []byte("Initial unstaged.\nAdded unstaged line.\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Chdir(repo)
	runFiles := func(args ...string) []string {
		t.Helper()
		out, err := runRoot(t, append([]string{"changed", "--json"}, args...)...)
		if err != nil {
			t.Fatalf("changed %v: %v\n%s", args, err, out)
		}
		var env struct {
			Files []string `json:"files"`
		}
		if err := json.Unmarshal([]byte(out), &env); err != nil {
			t.Fatalf("unmarshal %v: %v\n%s", args, err, out)
		}
		return env.Files
	}

	if got := runFiles(); strings.Join(got, ",") != "unstaged.md" {
		t.Fatalf("default changed files = %v, want [unstaged.md]", got)
	}
	if got := runFiles("--staged"); strings.Join(got, ",") != "staged.md" {
		t.Fatalf("--staged changed files = %v, want [staged.md]", got)
	}
	if got := runFiles("--base", "HEAD"); strings.Join(got, ",") != "staged.md,unstaged.md" {
		t.Fatalf("--base HEAD changed files = %v, want [staged.md unstaged.md]", got)
	}
}
