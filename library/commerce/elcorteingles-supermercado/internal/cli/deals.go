// Copyright 2026 André Lamelas and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"sort"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/commerce/elcorteingles-supermercado/internal/store"
)

type dealRow struct {
	ProductID   string  `json:"product_id"`
	Description string  `json:"description"`
	Price       float64 `json:"price"`
	SalePrice   float64 `json:"sale_price"`
	DiscountPct float64 `json:"discount_pct"`
	LowestSeen  float64 `json:"lowest_seen"`
	AtLowest    bool    `json:"at_lowest_seen"`
}

type dealsView struct {
	Deals          []dealRow `json:"deals"`
	ScannedProduct int       `json:"scanned_products"`
	MaxScan        int       `json:"max_scan"`
	FetchFailures  []string  `json:"fetch_failures"`
	Note           string    `json:"note,omitempty"`
}

func lowestSeen(db *store.Store, id string) float64 {
	var low float64
	_ = db.DB().QueryRow(`SELECT COALESCE(MIN(sale_price),0) FROM eci_price_snapshots WHERE product_id=?`, id).Scan(&low)
	return low
}

func newNovelDealsCmd(flags *rootFlags) *cobra.Command {
	var limit, maxScan int
	cmd := &cobra.Command{
		Use:   "deals",
		Short: "Your usual products (from this CLI's add history) on promotion now, against the lowest price seen before",
		Long: "Re-checks live prices for the products in your local history (most-bought first) and lists those whose sale price is below the regular price. " +
			"Each check records a price snapshot, so 'lowest_seen' gets more meaningful over time.",
		Example:     "  elcorteingles-supermercado-pp-cli deals --limit 20 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "deals")
			}
			if requiredInputWaived() && maxScan > 3 {
				maxScan = 3
			}
			view := dealsView{Deals: make([]dealRow, 0), MaxScan: maxScan, FetchFailures: make([]string, 0)}
			db := ledger(cmd)
			if db == nil {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			defer closeLedger(db)
			items, err := usualItems(db, time.Now())
			if err != nil {
				return err
			}
			if len(items) == 0 {
				view.Note = "no history yet: products you add with this CLI are re-priced here"
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			for _, u := range items {
				if view.ScannedProduct >= maxScan {
					break
				}
				view.ScannedProduct++
				query := u.Description
				if old, ok := storedProduct(db, u.ProductID); ok && old.Description != "" {
					query = old.Description
				}
				ps, err := eciSearch(cmd.Context(), c, query, 1)
				if err != nil {
					view.FetchFailures = append(view.FetchFailures, fmt.Sprintf("%s: %v", u.Description, err))
					continue
				}
				// Read the historic low before today's snapshot is recorded.
				lows := map[string]float64{}
				for _, p := range ps {
					if p.ID == u.ProductID {
						lows[p.ID] = lowestSeen(db, p.ID)
					}
				}
				recordProducts(db, ps)
				for _, p := range ps {
					if p.ID != u.ProductID || !p.OnPromo {
						continue
					}
					low, ok := lows[p.ID]
					if !ok || low == 0 {
						low = p.SalePrice
					}
					view.Deals = append(view.Deals, dealRow{ProductID: p.ID, Description: p.Description, Price: p.Price, SalePrice: p.SalePrice,
						DiscountPct: math.Round((1-p.SalePrice/p.Price)*1000) / 10, LowestSeen: low, AtLowest: p.SalePrice <= low})
				}
			}
			sort.SliceStable(view.Deals, func(i, j int) bool { return view.Deals[i].DiscountPct > view.Deals[j].DiscountPct })
			if limit > 0 && len(view.Deals) > limit {
				view.Deals = view.Deals[:limit]
			}
			if n := len(view.FetchFailures); n > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d price checks failed\n", n, view.ScannedProduct)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if len(view.Deals) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "No promotions on your usual products (checked %d). %s\n", view.ScannedProduct, view.Note)
				return nil
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "PRODUCT\tNOW\tWAS\tOFF\tLOWEST SEEN")
			for _, r := range view.Deals {
				fmt.Fprintf(tw, "%s\t%s\t%s\t%.0f%%\t%s\n", trunc(r.Description, 50), eur(r.SalePrice), eur(r.Price), r.DiscountPct, eur(r.LowestSeen))
			}
			return tw.Flush()
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum deals to show")
	cmd.Flags().IntVar(&maxScan, "max-scan", 30, "Maximum usual products to re-price (one search each)")
	return cmd
}
