// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/lt"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		for _, c := range root.Commands() {
			if c.Name() == "check" {
				root.RemoveCommand(c)
			}
		}
		root.AddCommand(newLTCheckCmd(flags))
		root.AddCommand(newLTFixCmd(flags))
	})
}

func newLTCheckCmd(flags *rootFlags) *cobra.Command {
	var o ltCheckOpts
	var text string
	var failOnMatch, noStore bool
	cmd := &cobra.Command{
		Use:   "check [file...]",
		Short: "Grammar-, style- and spell-check text, files or stdin with file:line:col output",
		Long: strings.Trim(`
Check text with LanguageTool. Input comes from --text, file arguments ("-" reads
stdin), or piped stdin. Large inputs are split into requests under the free-tier
20KB limit and paced at 20 requests/minute against the public API. Markdown files
(.md) skip code blocks, inline code, URLs and markup automatically.

Human output is compiler style (file:line:col: [RULE] message). --json returns
{files, matches[], total}; each match carries file, line, column, rule (id,
category, issueType), message and replacements. Every run is stored locally for
'stats', 'report' and 'baseline'. Exit code 1 with --fail-on-match when matches remain.`, "\n"),
		Example: strings.Trim(`
  languagetool-pp-cli check --text "This are a test." --language en-US
  languagetool-pp-cli check README.md docs/guide.md --category TYPOS,GRAMMAR
  cat draft.txt | languagetool-pp-cli check --language en-GB --agent
  languagetool-pp-cli check CHANGELOG.md --disabled-rules WHITESPACE_RULE --fail-on-match`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:typed-exit-codes": "0,1,2,5,7,10"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 && isTerminalReader(cmd) {
				return cmd.Help()
			}
			if err := o.validate(); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "check")
			}
			var docs []ltDoc
			var err error
			if o.data == "" {
				if text == "" && len(args) == 0 {
					args = []string{"-"}
				}
				docs, err = readLTInputs(cmd, args, text, &o)
				if err != nil {
					return err
				}
			} else {
				docs = []ltDoc{{File: "<data>"}}
			}
			ctx, cancel := ltBoundCtx(cmd.Context(), flags, docs, &o)
			defer cancel()
			// The store is opened even with --no-store so the word list
			// still applies; --no-store only skips recording the run.
			// LANGUAGETOOL_NO_LOCAL_DATA=1 skips the store entirely.
			st, err := openLTStoreOptional(ctx)
			if err != nil {
				return err
			}
			if st != nil {
				defer st.Close()
			}
			res, err := runLTCheck(ctx, flags, docs, &o, "check", st, !noStore)
			if err != nil {
				return classifyLTErr(err)
			}
			if err := printLTResult(cmd, flags, res); err != nil {
				return err
			}
			if failOnMatch && res.Total > 0 {
				return findingsErr(res.Total)
			}
			return nil
		},
	}
	addLTCheckFlags(cmd, &o)
	cmd.Flags().StringVarP(&text, "text", "t", "", "Text to check (otherwise file arguments or stdin)")
	cmd.Flags().BoolVar(&failOnMatch, "fail-on-match", false, "Exit with code 1 when any match remains after filtering (for CI)")
	cmd.Flags().BoolVar(&noStore, "no-store", false, "Do not record this run in the local history")
	return cmd
}

func printLTResult(cmd *cobra.Command, flags *rootFlags, res *ltCheckResult) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), res, flags)
	}
	w := cmd.OutOrStdout()
	for _, d := range res.Matches {
		fmt.Fprintln(w, terminalText(w, lt.LintLine(d)))
	}
	lang := ""
	if len(res.Files) > 0 {
		lang = res.Files[0].Language
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "%d match(es) in %d input(s)", res.Total, len(res.Files))
	if lang != "" {
		fmt.Fprintf(cmd.ErrOrStderr(), " [%s]", lang)
	}
	if res.SuppressedByWordList > 0 {
		fmt.Fprintf(cmd.ErrOrStderr(), ", %d suppressed by word list", res.SuppressedByWordList)
	}
	if res.RunID > 0 {
		fmt.Fprintf(cmd.ErrOrStderr(), " (run %d)", res.RunID)
	}
	fmt.Fprintln(cmd.ErrOrStderr())
	return nil
}

func newLTFixCmd(flags *rootFlags) *cobra.Command {
	var o ltCheckOpts
	var text string
	var showEdits bool
	cmd := &cobra.Command{
		Use:   "fix [file]",
		Short: "Apply LanguageTool's top suggestion for each match and print the corrected text",
		Long: strings.Trim(`
Check one input (--text, a file, or stdin) and apply the first suggested
replacement of every match that has one, skipping overlapping matches. Prints the
corrected text to stdout; files are never modified in place. --json returns
{original, corrected, edits[]} so an agent can review each change. Filters
(--rule, --category, --issue-type) limit which matches are applied.`, "\n"),
		Example: strings.Trim(`
  languagetool-pp-cli fix --text "I has a eror here." --language en-US
  languagetool-pp-cli fix draft.md --category TYPOS > draft.fixed.md
  languagetool-pp-cli fix --text "Their going home." --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:typed-exit-codes": "0,2,5,7"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 && isTerminalReader(cmd) {
				return cmd.Help()
			}
			if err := o.validate(); err != nil {
				return err
			}
			if err := o.rejectData("fix"); err != nil {
				return err
			}
			if len(args) > 1 {
				return usageErr(fmt.Errorf("fix takes one input file, got %d", len(args)))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "fix")
			}
			if text == "" && len(args) == 0 {
				args = []string{"-"}
			}
			docs, err := readLTInputs(cmd, args, text, &o)
			if err != nil {
				return err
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
			res, err := runLTCheck(ctx, flags, docs, &o, "fix", st, true)
			if err != nil {
				return classifyLTErr(err)
			}
			corrected, edits := lt.ApplyFixes(docs[0].Content, res.Matches)
			out := map[string]any{"file": docs[0].File, "original": docs[0].Content, "corrected": corrected, "edits": edits, "matches": res.Total}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), out, flags)
			}
			fmt.Fprint(cmd.OutOrStdout(), corrected)
			if !strings.HasSuffix(corrected, "\n") {
				fmt.Fprintln(cmd.OutOrStdout())
			}
			if showEdits || len(edits) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "applied %d of %d match(es)\n", len(edits), res.Total)
			}
			return nil
		},
	}
	addLTCheckFlags(cmd, &o)
	cmd.Flags().StringVarP(&text, "text", "t", "", "Text to fix (otherwise a file argument or stdin)")
	cmd.Flags().BoolVar(&showEdits, "show-edits", false, "Always print the applied-edit count to stderr")
	return cmd
}
