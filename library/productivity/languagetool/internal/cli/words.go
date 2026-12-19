// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/productivity/languagetool/internal/lt"
)

func newNovelWordsCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "words",
		Short:       "Manage the local accepted-word list that suppresses spelling matches (free personal dictionary)",
		Example:     "  languagetool-pp-cli words add Kubernetes gRPC",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:parent-group": "true", "pp:typed-exit-codes": "0,2"},
		RunE:        parentNoSubcommandRunE(flags),
	}
	addNovelCommandIfAbsent(cmd, newNovelWordsAddCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelWordsListCmd(flags))
	addNovelCommandIfAbsent(cmd, newNovelWordsRemoveCmd(flags))
	return cmd
}

func newNovelWordsListCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:         "list",
		Short:       "List words in the local accepted-word list",
		Example:     "  languagetool-pp-cli words list --json",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "words list")
			}
			dbPath := defaultDBPath("languagetool-pp-cli")
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), make([]lt.WordEntry, 0), flags)
				}
				fmt.Fprintln(cmd.OutOrStdout(), "No words yet. Add some with: languagetool-pp-cli words add <word>")
				return nil
			}
			st, err := openLTStore(cmd.Context())
			if err != nil {
				return err
			}
			defer st.Close()
			ws, err := lt.ListWords(cmd.Context(), st.DB())
			if err != nil {
				return storeErr(err)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), ws, flags)
			}
			if len(ws) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No words yet. Add some with: languagetool-pp-cli words add <word>")
				return nil
			}
			for _, w := range ws {
				fmt.Fprintln(cmd.OutOrStdout(), w.Word)
			}
			return nil
		},
	}
}

func newNovelWordsRemoveCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:         "remove <word> [word...]",
		Short:       "Remove words from the local accepted-word list",
		Example:     "  languagetool-pp-cli words remove gRPC",
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "local", "pp:happy-args": "word=gRPC"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "words remove")
			}
			if len(args) == 0 {
				return usageErr(fmt.Errorf("at least one word is required"))
			}
			if err := requireLocalData("words remove"); err != nil {
				return err
			}
			st, err := openLTStore(cmd.Context())
			if err != nil {
				return err
			}
			defer st.Close()
			n, err := lt.RemoveWords(cmd.Context(), st.DB(), args)
			if err != nil {
				return storeErr(err)
			}
			out := map[string]any{"removed": n, "requested": len(args), "words": args}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), out, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "removed %d of %d: %s\n", n, len(args), strings.Join(args, ", "))
			return nil
		},
	}
}
