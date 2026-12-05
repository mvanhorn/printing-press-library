// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/lt"
)

func newNovelBaselineCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "baseline",
		Short:       "Snapshot current matches and fail only on new ones (adopt prose linting on existing docs)",
		Example:     "  languagetool-pp-cli baseline diff README.md",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelBaselineSaveCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelBaselineDiffCmd(flags))
	return cmd
}

func newNovelBaselineSaveCmd(flags *rootFlags) *cobra.Command {
	var o ltCheckOpts
	cmd := &cobra.Command{
		Use:   "save <file> [file...]",
		Short: "Check files and save every current match as the accepted baseline",
		Long: strings.Trim(`
Check the files live and store each match's fingerprint (absolute file path +
rule + matched text + sentence, position independent) with its occurrence count
as the accepted baseline for that file. Keys use the absolute path, so two
checkouts never share a baseline; sentences themselves are not stored.
Re-running replaces the baseline for those files. Pair with 'baseline diff'.`, "\n"),
		Example:     "  languagetool-pp-cli baseline save README.md docs/guide.md",
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "live", "pp:happy-args": "file=CHANGELOG.md"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "baseline save")
			}
			if len(args) == 0 {
				return usageErr(fmt.Errorf("at least one file is required"))
			}
			if err := o.validate(); err != nil {
				return err
			}
			if err := o.rejectData("baseline save"); err != nil {
				return err
			}
			if err := requireLocalData("baseline save"); err != nil {
				return err
			}
			docs, err := readLTInputs(cmd, args, "", &o)
			if err != nil {
				return err
			}
			ctx, cancel := ltBoundCtx(cmd.Context(), flags, docs, &o)
			defer cancel()
			st, err := openLTStore(ctx)
			if err != nil {
				return err
			}
			defer st.Close()
			res, err := runLTCheck(ctx, flags, docs, &o, "baseline save", st, true)
			if err != nil {
				return classifyLTErr(err)
			}
			files := make([]string, 0, len(docs))
			keys := make([]string, 0, len(docs))
			for _, d := range docs {
				files = append(files, d.File)
				keys = append(keys, ltBaselineKey(d.File))
			}
			n, err := lt.SaveBaseline(ctx, st.DB(), keys, ltBaselineMatches(res.Matches))
			if err != nil {
				return storeErr(err)
			}
			out := map[string]any{"files": files, "saved_occurrences": n, "matches": res.Total, "run_id": res.RunID}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), out, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "baseline saved: %d occurrence(s) across %d file(s)\n", n, len(files))
			return nil
		},
	}
	addLTCheckFlags(cmd, &o)
	return cmd
}
