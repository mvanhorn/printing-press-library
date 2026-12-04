// Copyright 2026 André Lamelas and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newNovelListsAddTextCmd(flags *rootFlags) *cobra.Command {
	var strict bool
	cmd := &cobra.Command{
		Use:   "add-text <list> <lines>",
		Short: "Add free-text items to a shopping list ('add this to the shopping list'), with a per-line report",
		Long: "Use this command to save free-text items onto an ECI shopping list for later; it shows on the website and app too. " +
			"Each line (or ';'-separated item) is resolved to a concrete product. " +
			"<list> is a list name or id; use \"default\" for your default list. " +
			"Do NOT use it to put items directly in the cart; use 'cart add-list' instead.",
		Example:     "  elcorteingles-supermercado-pp-cli lists add-text \"Lista de compras\" \"azeite; 2 kg laranjas\" --dry-run",
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "live", "pp:happy-args": "list=default;lines=leite meio gordo", "pp:verified-by-proof": "lists-add-text-lifecycle.md"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if harnessDryRun(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "lists add-text")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<list> and <lines> are required, e.g. lists add-text default \"azeite\""))
			}
			c, err := eciClient(flags)
			if err != nil {
				return err
			}
			l, err := resolveList(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			return addLines(cmd, flags, splitLines(args[1:]), l.ID, strict)
		},
	}
	cmd.Flags().BoolVar(&strict, "strict", false, "Skip ambiguous lines instead of adding the best guess")
	return cmd
}
