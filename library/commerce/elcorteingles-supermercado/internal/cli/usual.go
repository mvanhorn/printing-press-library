// Copyright 2026 André Lamelas and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"math"
	"os"
	"sort"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/commerce/elcorteingles-supermercado/internal/store"
)

type usualItem struct {
	ProductID   string  `json:"product_id"`
	Description string  `json:"description"`
	Times       int     `json:"times"`
	AvgQty      float64 `json:"avg_qty"`
	LastAdded   string  `json:"last_added"`
	Score       float64 `json:"score"`
}

// usualItems ranks products by add frequency with a recency decay (half-life 30 days).
func usualItems(db *store.Store, now time.Time) ([]usualItem, error) {
	rows, err := db.DB().Query(`SELECT product_id, MAX(description), COUNT(*), AVG(qty), MAX(at) FROM eci_events WHERE target IN ('cart','list') GROUP BY product_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]usualItem, 0)
	for rows.Next() {
		var u usualItem
		if err := rows.Scan(&u.ProductID, &u.Description, &u.Times, &u.AvgQty, &u.LastAdded); err != nil {
			return nil, err
		}
		u.Score = usualScore(u.Times, u.LastAdded, now)
		u.AvgQty = math.Round(u.AvgQty*100) / 100
		out = append(out, u)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out, rows.Err()
}

func usualScore(times int, last string, now time.Time) float64 {
	t, err := time.Parse(time.RFC3339, last)
	if err != nil {
		return float64(times)
	}
	age := now.Sub(t).Hours() / 24
	return math.Round(float64(times)*math.Pow(0.5, age/30)*100) / 100
}

func newNovelUsualCmd(flags *rootFlags) *cobra.Command {
	var limit int
	var toCart bool
	cmd := &cobra.Command{
		Use:   "usual",
		Short: "See (and optionally re-add) the products you add most through this CLI, ranked by frequency and recency",
		Long: "Ranks products by how often and how recently you added them through this CLI (cart and list writes are recorded locally). " +
			"With --to-cart, adds them to the cart at their usual quantity (combine with --dry-run to preview). " +
			"Use this command to see or re-add items you buy most often. Do NOT use it to push a specific named list into the cart; use 'lists to-cart' instead.",
		Example:     "  elcorteingles-supermercado-pp-cli usual --limit 10 --agent",
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "local", "pp:verified-by-proof": "usual-lifecycle.md"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) && (!toCart || requiredInputWaived()) {
				return writeDryRun(cmd.OutOrStdout(), flags, "usual")
			}
			dbPath := defaultDBPath(eciCLIName)
			if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
				fmt.Fprintf(cmd.ErrOrStderr(), "no local history yet at %s\nadd items with 'cart add-list' or 'lists add-text' and they will show up here\n", dbPath)
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					return printJSONFiltered(cmd.OutOrStdout(), make([]usualItem, 0), flags)
				}
				return nil
			}
			db := ledger(cmd)
			if db == nil {
				return configErr(fmt.Errorf("cannot open local ledger at %s", dbPath))
			}
			defer closeLedger(db)
			items, err := usualItems(db, time.Now())
			if err != nil {
				return err
			}
			if limit > 0 && len(items) > limit {
				items = items[:limit]
			}
			if toCart {
				if !flags.dryRun && !flags.yes {
					return usageErr(fmt.Errorf("usual --to-cart adds up to %d products to the cart; preview with --dry-run, then re-run with --yes", limit))
				}
				c, err := eciClient(flags)
				if err != nil {
					return err
				}
				res := writeResult{Action: "usual to cart", DryRun: flags.dryRun, Results: make([]matchResult, 0, len(items))}
				for _, u := range items {
					if u.Score < 0.1 { // not added in months
						continue
					}
					p, ok := storedProduct(db, u.ProductID)
					if !ok {
						res.Skipped++
						continue
					}
					// History holds cart-step quantities (packs, boxes): snap, don't reconvert.
					q, note := snapQty(u.AvgQty, p)
					m := matchResult{Line: u.Description, Query: u.ProductID, Status: "matched", Qty: q, QtyNote: note, Best: &p, Outcome: "would add", Candidates: []matchCandidate{}}
					if !flags.dryRun {
						if err := eciAddToCart(cmd.Context(), c, p, q); err != nil {
							m.Outcome, m.Error = "failed", err.Error()
							res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", p.Description, err))
							res.Skipped++
							res.Results = append(res.Results, m)
							continue
						}
						m.Outcome = "added"
						recordEvent(db, p, q, "cart")
						res.Written++
					}
					res.Results = append(res.Results, m)
				}
				return finishWrite(cmd, flags, res)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), items, flags)
			}
			if len(items) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No history yet. Items you add with this CLI are remembered here.")
				return nil
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "PRODUCT\tTIMES\tUSUAL QTY\tLAST ADDED\tID")
			for _, u := range items {
				fmt.Fprintf(tw, "%s\t%d\t%g\t%.10s\t%s\n", trunc(u.Description, 50), u.Times, u.AvgQty, u.LastAdded, u.ProductID)
			}
			return tw.Flush()
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum products to show")
	cmd.Flags().BoolVar(&toCart, "to-cart", false, "Add the listed products to the cart at their usual quantity")
	return cmd
}
