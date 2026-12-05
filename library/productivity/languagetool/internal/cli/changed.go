// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/lt"
)

// changedDiffArgs builds the git diff argv for 'changed'. --no-relative keeps
// paths repo-root-relative even when the user's config sets diff.relative, so
// they resolve against --show-toplevel; quotePath, fixed prefixes and
// --no-renames keep the "+++ b/<path>" headers predictable.
func changedDiffArgs(staged bool, base string) []string {
	args := []string{"-c", "core.quotePath=false", "diff", "--no-relative", "--unified=0", "--no-color", "--no-ext-diff",
		"--no-renames", "--src-prefix=a/", "--dst-prefix=b/", "--diff-filter=AM"}
	if staged {
		args = append(args, "--cached")
	}
	args = append(args, "--end-of-options")
	if base != "" {
		args = append(args, base)
	}
	return append(args, "--")
}

func newNovelChangedCmd(flags *rootFlags) *cobra.Command {
	var o ltCheckOpts
	var base string
	var staged, failOnMatch, all bool
	cmd := &cobra.Command{
		Use:   "changed",
		Short: "Check only the lines a git diff touched, so PR checks stay fast and on-topic.",
		Long: strings.Trim(`
Use this command to check only the lines touched in a git diff, typically on a PR.
Do NOT use it to suppress known issues across whole files; use baseline diff
instead.

Runs 'git diff --unified=0' against --base (default: unstaged edits only;
use --staged for staged edits or --base HEAD for both), checks each changed
prose file (.md, .txt, .rst, .adoc unless --all-files) live, and keeps matches
whose line falls inside an added or modified hunk. Then 'report --format github'
annotates the PR.`, "\n"),
		Example: strings.Trim(`
  languagetool-pp-cli changed --base origin/main
  languagetool-pp-cli changed --staged --fail-on-match`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:typed-exit-codes": "0,1,2,5,7,10"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := o.validate(); err != nil {
				return err
			}
			if err := o.rejectData("changed"); err != nil {
				return err
			}
			if strings.HasPrefix(base, "-") {
				return usageErr(fmt.Errorf("--base must be a git revision, not an option: %q", base))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "changed")
			}
			gitArgs := changedDiffArgs(staged, base)
			// Check for a work tree first: outside one, git diff falls back
			// to --no-index mode and treats the revision as a path.
			top, topErr := exec.CommandContext(cmd.Context(), "git", "rev-parse", "--show-toplevel").Output()
			if topErr != nil {
				out := map[string]any{"base": base, "staged": staged, "files": make([]string, 0), "matches": make([]lt.Diag, 0), "total": 0, "checked_matches": 0,
					"note": "not inside a git repository; run changed from a git work tree"}
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), out, flags)
				}
				fmt.Fprintln(cmd.OutOrStdout(), "Not inside a git repository; nothing to check.")
				return nil
			}
			var stderr bytes.Buffer
			gc := exec.CommandContext(cmd.Context(), "git", gitArgs...)
			gc.Stderr = &stderr
			outB, err := gc.Output()
			if err != nil {
				return usageErr(fmt.Errorf("git diff failed (run inside a git repository; check --base): %s", strings.TrimSpace(stderr.String())))
			}
			hunks := lt.ParseDiffHunks(string(outB))
			paths := make([]string, 0, len(hunks))
			for p := range hunks {
				if all || lt.IsProseFile(p) {
					paths = append(paths, p)
				}
			}
			sort.Strings(paths)
			root := strings.TrimSpace(string(top))
			docs := make([]ltDoc, 0, len(paths))
			skipped := make([]string, 0)
			for _, p := range paths {
				var b []byte
				var rerr error
				if staged {
					// Hunk line numbers come from the index, so read the
					// staged blob rather than the working tree.
					b, rerr = exec.CommandContext(cmd.Context(), "git", "show", "--end-of-options", ":"+p).Output() // #nosec G204 -- fixed git binary, argv (no shell), path after --end-of-options
				} else {
					full := p
					if root != "" {
						full = root + string(os.PathSeparator) + p
					}
					b, rerr = os.ReadFile(full) // #nosec G304 -- path comes from git diff output inside the user's own work tree
				}
				if rerr != nil {
					skipped = append(skipped, p)
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: skipping %s: %v\n", p, rerr)
					continue
				}
				docs = append(docs, ltDoc{File: p, Content: string(b), Markdown: !o.plain && (o.markdown || lt.IsMarkdownFile(p))})
			}
			out := map[string]any{"base": base, "staged": staged, "files": paths, "matches": make([]lt.Diag, 0), "total": 0, "checked_matches": 0}
			if len(skipped) > 0 {
				out["skipped_files"] = skipped
			}
			ctx, cancel := ltBoundCtx(cmd.Context(), flags, docs, &o)
			defer cancel()
			st, err := openLTStoreOptional(ctx)
			if err != nil {
				return err
			}
			if st != nil {
				defer st.Close()
			}
			if len(docs) == 0 {
				// Record the clean run so a following 'report' reflects this
				// check instead of re-rendering an older run's findings.
				if st != nil {
					runID, err := lt.SaveRun(ctx, st.DB(), "changed", "", paths, 0, nil)
					if err != nil {
						return storeErr(err)
					}
					out["run_id"] = runID
				}
				out["note"] = "no changed prose files in the diff"
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), out, flags)
				}
				fmt.Fprintln(cmd.OutOrStdout(), "No changed prose files in the diff.")
				return nil
			}
			// Pass the store for the word list; the run is saved below with
			// only the matches on changed lines.
			res, err := runLTCheck(ctx, flags, docs, &o, "changed", st, false)
			if err != nil {
				return classifyLTErr(err)
			}
			kept := make([]lt.Diag, 0)
			for _, d := range res.Matches {
				if lt.InRanges(d.Line, hunks[d.File]) {
					kept = append(kept, d)
				}
			}
			words := 0
			for _, d := range docs {
				words += lt.WordCount(d.Content)
			}
			var runID int64
			if st != nil {
				runID, err = lt.SaveRun(ctx, st.DB(), "changed", "", paths, words, kept)
				if err != nil {
					return storeErr(err)
				}
			}
			out["matches"], out["total"], out["checked_matches"], out["run_id"] = kept, len(kept), res.Total, runID
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if err := printJSONFiltered(cmd.OutOrStdout(), out, flags); err != nil {
					return err
				}
			} else {
				for _, d := range kept {
					fmt.Fprintln(cmd.OutOrStdout(), terminalText(cmd.OutOrStdout(), lt.LintLine(d)))
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "%d match(es) on changed lines (%d in the whole files) across %d file(s) (run %d)\n", len(kept), res.Total, len(docs), runID)
			}
			if failOnMatch && len(kept) > 0 {
				return findingsErr(len(kept))
			}
			return nil
		},
	}
	addLTCheckFlags(cmd, &o)
	cmd.Flags().StringVar(&base, "base", "", "Git revision to diff against, e.g. origin/main or HEAD (default: unstaged edits vs index; with --staged: index vs HEAD)")
	cmd.Flags().BoolVar(&staged, "staged", false, "Diff the staged index instead of the working tree")
	cmd.Flags().BoolVar(&all, "all-files", false, "Check every changed file, not only prose files (.md, .txt, .rst, .adoc)")
	cmd.Flags().BoolVar(&failOnMatch, "fail-on-match", false, "Exit with code 1 when changed lines have matches (for CI)")
	return cmd
}
