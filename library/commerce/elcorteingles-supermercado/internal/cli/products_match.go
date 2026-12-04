// Copyright 2026 André Lamelas and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func newNovelProductsMatchCmd(flags *rootFlags) *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "match <text>",
		Short: "Resolve free text like '2 kg laranjas' to ranked concrete products with reasons and a valid quantity",
		Long: "Use this command to preview which product a free-text item resolves to, without changing anything. " +
			"Ranking uses word match, the site's relevance, your own add history and price per unit. " +
			"Do NOT use this command to put items in the cart; use 'cart add-list' instead. " +
			"Do NOT use it to save items to a favourite list; use 'lists add-text' instead.",
		Example:     "  elcorteingles-supermercado-pp-cli products match \"leite meio gordo\" --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "text=leite meio gordo"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "products match")
			}
			lines := splitLines(args)
			if len(lines) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<text> is required, e.g. products match \"2 kg laranjas\""))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			db := ledger(cmd)
			defer closeLedger(db)
			hist := purchaseHistory(db)
			results := make([]matchResult, 0, len(lines))
			for _, line := range lines {
				m, seen, err := resolveLine(cmd.Context(), c, line, hist, limit)
				if err != nil {
					return eciErr(err)
				}
				recordProducts(db, seen)
				results = append(results, m)
			}
			matched := 0
			for _, m := range results {
				if m.Status != "unmatched" {
					matched++
				}
			}
			var perr error
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if len(results) == 1 {
					perr = printJSONFiltered(cmd.OutOrStdout(), results[0], flags)
				} else {
					perr = printJSONFiltered(cmd.OutOrStdout(), results, flags)
				}
				if perr == nil && matched == 0 {
					return notFoundErr(fmt.Errorf("no product matches %q", strings.Join(lines, "; ")))
				}
				return perr
			}
			for _, m := range results {
				note := ""
				if m.QtyNote != "" {
					note = ", " + m.QtyNote
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%q → %s (qty %g%s)\n", m.Line, m.Status, m.Qty, note)
				tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
				for i, cand := range m.Candidates {
					fmt.Fprintf(tw, "  %d.\t%s\t%s\t%s\t%.1f\t%v\n", i+1, cand.Product.ID, trunc(cand.Product.Description, 48), eur(cand.Product.SalePrice), cand.Score, cand.Reasons)
				}
				_ = tw.Flush()
			}
			if matched == 0 {
				return notFoundErr(fmt.Errorf("no product matches %q", strings.Join(lines, "; ")))
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 5, "Candidates to return per line")
	return cmd
}
