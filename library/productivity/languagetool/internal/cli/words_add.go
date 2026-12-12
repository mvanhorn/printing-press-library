// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/lt"
)

func newNovelWordsAddCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "add <word> [word...]",
		Short: "Keep a project word list so product names and jargon stop showing up as spelling errors, without a premium account.",
		Long: strings.Trim(`
Add words to the local accepted-word list. check, fix, baseline and changed drop
spelling matches (issue type misspelling or category TYPOS) whose matched text is
in the list, case-insensitively. This replaces LanguageTool's premium personal
dictionary for keyless users; nothing is sent to the server.`, "\n"),
		Example:     "  languagetool-pp-cli words add Kubernetes gRPC",
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "local", "pp:happy-args": "word=Kubernetes", "pp:live-happy-path": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "words add")
			}
			if len(args) == 0 {
				return usageErr(fmt.Errorf("at least one word is required"))
			}
			if err := requireLocalData("words add"); err != nil {
				return err
			}
			st, err := openLTStore(cmd.Context())
			if err != nil {
				return err
			}
			defer st.Close()
			n, err := lt.AddWords(cmd.Context(), st.DB(), args)
			if err != nil {
				return storeErr(err)
			}
			out := map[string]any{"added": n, "requested": len(args), "words": args}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), out, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "added %d new of %d: %s\n", n, len(args), strings.Join(args, ", "))
			return nil
		},
	}
	return cmd
}
