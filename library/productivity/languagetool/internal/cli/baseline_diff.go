// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/lt"
)

func newNovelBaselineDiffCmd(flags *rootFlags) *cobra.Command {
	var o ltCheckOpts
	var failOnNew bool
	cmd := &cobra.Command{
		Use:   "diff <file> [file...]",
		Short: "Compare current matches to a saved baseline snapshot and fail CI only on matches that are new.",
		Long: strings.Trim(`
Use this command to adopt prose linting on existing files by failing only on
matches that are new since a saved snapshot. Do NOT use it to restrict checking
to lines changed in a git diff; use changed instead.

Checks the files live and compares each match fingerprint with 'baseline save',
consuming one saved occurrence per match: a second copy of a known mistake is
reported as new. Reports new matches and how many baseline occurrences are now
fixed. --fail-on-new exits 1 when anything new appears.`, "\n"),
		Example: strings.Trim(`
  languagetool-pp-cli baseline diff README.md --fail-on-new
  languagetool-pp-cli baseline diff docs/*.md --fail-on-new`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:typed-exit-codes": "0,1,2,5,7,10", "pp:happy-args": "file=CHANGELOG.md"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if err := o.validate(); err != nil {
				return err
			}
			if err := o.rejectData("baseline diff"); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "baseline diff")
			}
			if len(args) == 0 {
				return usageErr(fmt.Errorf("at least one file is required"))
			}
			docs, err := readLTInputs(cmd, args, "", &o)
			if err != nil {
				return err
			}
			if err := requireLocalData("baseline diff"); err != nil {
				return err
			}
			ctx, cancel := ltBoundCtx(cmd.Context(), flags, docs, &o)
			defer cancel()
			st, err := openLTStore(ctx)
			if err != nil {
				return err
			}
			defer st.Close()
			files := make([]string, 0, len(docs))
			keys := make([]string, 0, len(docs))
			for _, d := range docs {
				files = append(files, d.File)
				keys = append(keys, ltBaselineKey(d.File))
			}
			base, baseCount, err := lt.BaselineCounts(ctx, st.DB(), keys)
			if err != nil {
				return storeErr(err)
			}
			res, err := runLTCheck(ctx, flags, docs, &o, "baseline diff", st, true)
			if err != nil {
				return classifyLTErr(err)
			}
			newIdx, still, fixed := lt.DiffBaseline(base, ltBaselineMatches(res.Matches))
			newOnes := make([]lt.Diag, 0, len(newIdx))
			for _, i := range newIdx {
				newOnes = append(newOnes, res.Matches[i])
			}
			out := map[string]any{"files": files, "baseline_occurrences": baseCount, "new": newOnes, "new_count": len(newOnes), "still_present": still, "fixed_since_baseline": fixed, "run_id": res.RunID}
			if baseCount == 0 {
				out["note"] = "no baseline saved for these files; every match counts as new. Run 'baseline save' first."
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if err := printJSONFiltered(cmd.OutOrStdout(), out, flags); err != nil {
					return err
				}
			} else {
				for _, d := range newOnes {
					fmt.Fprintln(cmd.OutOrStdout(), terminalText(cmd.OutOrStdout(), lt.LintLine(d)))
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "%d new, %d still present, %d fixed since baseline\n", len(newOnes), still, fixed)
			}
			if failOnNew && len(newOnes) > 0 {
				return findingsErr(len(newOnes))
			}
			return nil
		},
	}
	addLTCheckFlags(cmd, &o)
	cmd.Flags().BoolVar(&failOnNew, "fail-on-new", false, "Exit with code 1 when matches not in the baseline appear (for CI)")
	return cmd
}
