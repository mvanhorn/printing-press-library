// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/lt"
)

func runRoot(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(args)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	err := cmd.Execute()
	return out.String(), err
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	b, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, b)
	}
	return string(b)
}

func fakeLT(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"language":{"code":"en-US","detectedLanguage":{"code":"en-US"}},"matches":[]}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("LANGUAGETOOL_BASE_URL", srv.URL+"/v2")
	return srv
}

// diff.relative=true must not change which file 'changed' reads.
func TestChangedDiffArgsIgnoreDiffRelative(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q")
	gitRun(t, repo, "commit", "-q", "--allow-empty", "-m", "init")
	if err := os.MkdirAll(filepath.Join(repo, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "docs", "guide.md"), []byte("Some text.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "config", "diff.relative", "true")
	out := gitRun(t, filepath.Join(repo, "docs"), changedDiffArgs(true, "")...)
	hunks := lt.ParseDiffHunks(out)
	if _, ok := hunks["docs/guide.md"]; !ok {
		t.Fatalf("want repo-root-relative docs/guide.md, got %v", hunks)
	}
}

// A clean 'changed' run is recorded so 'report' does not re-render an older
// run's findings.
func TestChangedCleanDiffRecordsEmptyRun(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	testenv.Isolate(t)
	fakeLT(t)
	ctx := context.Background()
	st, err := openLTStore(ctx)
	if err != nil {
		t.Fatal(err)
	}
	old, err := lt.SaveRun(ctx, st.DB(), "check", "en-US", []string{"a.md"}, 3, []lt.Diag{{File: "a.md", Line: 1, Column: 1, Rule: lt.Rule{ID: "OLD"}, Message: "old"}})
	_ = st.Close()
	if err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q")
	gitRun(t, repo, "commit", "-q", "--allow-empty", "-m", "init")
	t.Chdir(repo)
	if out, err := runRoot(t, "changed", "--json"); err != nil {
		t.Fatalf("changed: %v\n%s", err, out)
	}
	st, err = openLTStore(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	latest, err := lt.LatestRunID(ctx, st.DB())
	if err != nil || latest <= old {
		t.Fatalf("latest run %d (old %d): %v", latest, old, err)
	}
	diags, err := lt.RunDiags(ctx, st.DB(), latest)
	if err != nil || len(diags) != 0 {
		t.Fatalf("clean run has diags: %v %v", diags, err)
	}
}

// LANGUAGETOOL_NO_LOCAL_DATA=1 keeps checked prose off disk and refuses
// commands that exist only to persist local state.
func TestNoLocalDataPersistsNothing(t *testing.T) {
	testenv.Isolate(t)
	fakeLT(t)
	t.Setenv(noLocalDataEnvVar, "1")
	if out, err := runRoot(t, "check", "--text", "Private text.", "--json"); err != nil {
		t.Fatalf("check: %v\n%s", err, out)
	}
	if _, err := os.Stat(defaultDBPath("languagetool-pp-cli")); !os.IsNotExist(err) {
		t.Fatalf("history database written despite opt-out: %v", err)
	}
	dir := t.TempDir()
	f := filepath.Join(dir, "a.md")
	if err := os.WriteFile(f, []byte("Text.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"baseline", "save", f}, {"baseline", "diff", f}, {"words", "add", "Kubernetes"}, {"words", "remove", "Kubernetes"}} {
		out, err := runRoot(t, args...)
		if err == nil || !strings.Contains(out+err.Error(), noLocalDataEnvVar) {
			t.Fatalf("%v should refuse under %s: %v\n%s", args, noLocalDataEnvVar, err, out)
		}
		if ExitCode(err) != 2 {
			t.Fatalf("%v exit = %d, want 2", args, ExitCode(err))
		}
		if _, err := os.Stat(defaultDBPath("languagetool-pp-cli")); !os.IsNotExist(err) {
			t.Fatalf("history database written by %v: %v", args, err)
		}
	}
	if _, err := os.Stat(defaultDBPath("languagetool-pp-cli")); !os.IsNotExist(err) {
		t.Fatalf("history database written by refused commands: %v", err)
	}
}

// The same relative path in two checkouts maps to different baseline keys.
func TestBaselineKeyIsAbsolutePerCheckout(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for _, d := range []string{a, b} {
		if err := os.WriteFile(filepath.Join(d, "README.md"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(a)
	ka := ltBaselineKey("README.md")
	t.Chdir(b)
	kb := ltBaselineKey("README.md")
	if ka == kb || !filepath.IsAbs(ka) || !filepath.IsAbs(kb) {
		t.Fatalf("keys not per checkout: %q %q", ka, kb)
	}
	ms := ltBaselineMatches([]lt.Diag{{File: "README.md", Rule: lt.Rule{ID: "R"}, MatchedText: "teh", Sentence: "teh x"}})
	if ms[0].Key != kb || ms[0].Fingerprint == "" {
		t.Fatalf("baseline match: %+v", ms[0])
	}
}

// README.md and ./README.md are one file: it is checked and counted once.
func TestBaselineDedupesFileAliases(t *testing.T) {
	testenv.Isolate(t)
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("README.md", []byte("This is is a test.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("README.md", "link.md"); err != nil {
		t.Fatal(err)
	}
	cmd := RootCmd()
	docs, err := readLTInputs(cmd, []string{"README.md", "./README.md", dir + "/README.md", "link.md"}, "", &ltCheckOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 1 || docs[0].File != "README.md" {
		t.Fatalf("docs = %+v, want one README.md", docs)
	}

	var checks int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checks++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"language":{"code":"en-US","detectedLanguage":{"code":"en-US"}},"matches":[{"message":"Repeated word","offset":5,"length":5,"replacements":[{"value":"is"}],"context":{"text":"This is is a test.","offset":5,"length":5},"sentence":"This is is a test.","rule":{"id":"ENGLISH_WORD_REPEAT_RULE","description":"repeat","issueType":"duplication","category":{"id":"MISC","name":"Misc"}}}]}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("LANGUAGETOOL_BASE_URL", srv.URL+"/v2")
	out, err := runRoot(t, "baseline", "save", "README.md", "./README.md", "--json")
	if err != nil {
		t.Fatalf("baseline save: %v\n%s", err, out)
	}
	if !strings.Contains(out, `"saved_occurrences": 1`) && !strings.Contains(out, `"saved_occurrences":1`) {
		t.Fatalf("aliases inflated the baseline: %s", out)
	}
	if checks != 1 {
		t.Fatalf("checked %d times, want 1", checks)
	}
}

// Five 18 KB files with --timeout 1s need about a minute of byte pacing on
// the public API. The pacing wait must not count against any deadline: only
// each HTTP request is bounded by --timeout.
func TestBytePacingDoesNotCancelBatch(t *testing.T) {
	srv := fakeLT(t)
	flags := &rootFlags{timeout: time.Second}
	chunk := strings.Repeat("a", 18*1024)
	docs := make([]ltDoc, 5)
	for i := range docs {
		docs[i] = ltDoc{File: fmt.Sprintf("f%d.md", i), Content: chunk}
	}
	o := &ltCheckOpts{maxBytes: lt.FreeTierMaxRequestBytes}
	ctx, cancel := ltBoundCtx(context.Background(), flags, docs, o)
	defer cancel()

	c := lt.NewClient(srv.URL+"/v2", flags.timeout, 0)
	if c.HTTP.Timeout != time.Second {
		t.Fatalf("per-request timeout = %v, want 1s", c.HTTP.Timeout)
	}
	c.Bytes = lt.NewByteWindow(lt.FreeTierBytesPerMinute, time.Minute)
	start := time.Now()
	fake := start
	var waited time.Duration
	c.Bytes.SetClock(func() time.Time { return fake }, func(ctx context.Context, d time.Duration) error {
		// Simulate the wait in fake time, honoring any real deadline as if
		// that much time had passed.
		if dl, ok := ctx.Deadline(); ok && fake.Add(d).After(dl) {
			return context.DeadlineExceeded
		}
		fake = fake.Add(d)
		waited += d
		return ctx.Err()
	})
	for i, d := range docs {
		if _, err := c.Check(ctx, d.Content, "", lt.CheckParams{Language: "en-US"}); err != nil {
			t.Fatalf("request %d cancelled after %v of pacing: %v", i+1, waited, err)
		}
	}
	if waited < 50*time.Second {
		t.Fatalf("byte pacing waited %v, want about a minute for 90 KB", waited)
	}
}

func runExecute(t *testing.T, args ...string) error {
	t.Helper()
	origArgs := os.Args
	origOut := os.Stdout
	origErr := os.Stderr
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		os.Args = origArgs
		os.Stdout = origOut
		os.Stderr = origErr
		_ = devNull.Close()
	}()
	os.Args = append([]string{"languagetool-pp-cli"}, args...)
	os.Stdout = devNull
	os.Stderr = devNull
	return Execute()
}

// Execute() runs journalInvocation and deriveFlagCorrections after ExecuteC;
// LANGUAGETOOL_NO_LOCAL_DATA=1 must keep both from writing journal files or
// opening the learn database, even after a paired flag correction.
func TestExecuteNoLocalDataSkipsJournalAndDerivation(t *testing.T) {
	t.Run("opt_out_writes_nothing", func(t *testing.T) {
		testenv.Isolate(t, cliutil.StateDir, cliutil.DataDir)
		fakeLT(t)
		t.Setenv(cliutil.VerifyEnvVar, "")
		t.Setenv(cliutil.DogfoodEnvVar, "")
		t.Setenv("LANGUAGETOOL_NO_LEARN", "")
		t.Setenv("LANGUAGETOOL_LEARN_NO_CAPTURE", "")
		t.Setenv("LANGUAGETOOL_LEARN_SESSION", "no-local-data-test")
		t.Setenv(noLocalDataEnvVar, "1")

		// Unknown flag followed by corrected retry would pair into a
		// flag_alias candidate if journaling or derivation were active.
		if err := runExecute(t, "check", "--lang", "en-US", "--text", "hi"); err == nil {
			t.Fatal("expected unknown flag error for --lang")
		}
		if err := runExecute(t, "check", "--language", "en-US", "--text", "Private text.", "--json"); err != nil {
			t.Fatalf("check via Execute: %v", err)
		}
		if err := runExecute(t, "words", "list", "--json"); err != nil {
			t.Fatalf("words list via Execute: %v", err)
		}

		stateDir, err := cliutil.StateDir()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(stateDir, "learn")); !os.IsNotExist(err) {
			t.Fatalf("learn journal directory created despite %s=1: %v", noLocalDataEnvVar, err)
		}
		if _, err := os.Stat(defaultDBPath("languagetool-pp-cli")); !os.IsNotExist(err) {
			t.Fatalf("history database created despite %s=1: %v", noLocalDataEnvVar, err)
		}
		if _, err := os.Stat(learnDBPath("")); !os.IsNotExist(err) {
			t.Fatalf("learn database created despite %s=1: %v", noLocalDataEnvVar, err)
		}
	})

	t.Run("control_without_opt_out_writes_journal", func(t *testing.T) {
		testenv.Isolate(t, cliutil.StateDir, cliutil.DataDir)
		fakeLT(t)
		t.Setenv(cliutil.VerifyEnvVar, "")
		t.Setenv(cliutil.DogfoodEnvVar, "")
		t.Setenv("LANGUAGETOOL_NO_LEARN", "")
		t.Setenv("LANGUAGETOOL_LEARN_NO_CAPTURE", "")
		t.Setenv("LANGUAGETOOL_LEARN_SESSION", "control-test")
		t.Setenv(noLocalDataEnvVar, "")

		if err := runExecute(t, "check", "--language", "en-US", "--text", "Public text.", "--json"); err != nil {
			t.Fatalf("check via Execute: %v", err)
		}
		stateDir, err := cliutil.StateDir()
		if err != nil {
			t.Fatal(err)
		}
		matches, err := filepath.Glob(filepath.Join(stateDir, "learn", "journal-*.jsonl"))
		if err != nil || len(matches) == 0 {
			t.Fatalf("control run should write a learn journal segment, got %v (err=%v)", matches, err)
		}
	})
}

// Invalid flag values must be rejected even when --dry-run is set.
func TestDryRunValidatesFlags(t *testing.T) {
	testenv.Isolate(t)
	cases := [][]string{
		{"check", "--level", "bogus", "--dry-run"},
		{"fix", "--max-request-bytes", "0", "--dry-run"},
		{"budget", "--rate", "-1", "--dry-run"},
		{"report", "--format", "pdf", "--dry-run"},
		{"stats", "--by", "bogus", "--dry-run"},
		{"changed", "--base", "-foo", "--dry-run"},
	}
	for _, args := range cases {
		out, err := runRoot(t, args...)
		if err == nil {
			t.Fatalf("%v succeeded under --dry-run, want validation error:\n%s", args, out)
		}
		if ExitCode(err) != 2 {
			t.Fatalf("%v exit = %d, want 2 (err=%v)", args, ExitCode(err), err)
		}
	}
}
