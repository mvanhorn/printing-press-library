// Copyright 2026 André Lamelas and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type swapPlan struct {
	From   cartLine    `json:"from"`
	To     *eciProduct `json:"to,omitempty"`
	Qty    float64     `json:"qty"`
	Reason string      `json:"reason"`
	DryRun bool        `json:"dry_run"`
	Done   bool        `json:"done"`
}

func isOwnBrand(p eciProduct) bool {
	b := fold(p.Brand + " " + p.Description)
	for _, ob := range strings.Split(eciOwnBrands, "|") {
		if strings.Contains(b, ob) {
			return true
		}
	}
	return false
}

// pickSubstitute ranks alternatives for a line: same-unit products, own brand
// first when cheaper is asked, then lowest price per unit.
func pickSubstitute(line cartLine, cands []eciProduct, cheaper bool, inStock func(eciProduct) bool) (eciProduct, string, bool) {
	ranked := rankProducts(line.Description, cands, nil)
	pool := make([]eciProduct, 0)
	for _, rc := range ranked {
		p := rc.Product
		if p.ID == line.ProductID || rc.Score < 2.5 || !inStock(p) {
			continue
		}
		if cheaper && (p.UnitPrice <= 0 || line.UnitPrice <= 0 || p.Unit != line.Unit || p.UnitPrice >= line.UnitPrice) {
			continue
		}
		pool = append(pool, p)
	}
	if len(pool) == 0 {
		return eciProduct{}, "", false
	}
	if cheaper {
		sort.SliceStable(pool, func(i, j int) bool {
			if isOwnBrand(pool[i]) != isOwnBrand(pool[j]) {
				return isOwnBrand(pool[i])
			}
			return pool[i].UnitPrice < pool[j].UnitPrice
		})
		return pool[0], fmt.Sprintf("cheaper per %s: %s vs %s", strings.ToLower(line.Unit), eur(pool[0].UnitPrice), eur(line.UnitPrice)), true
	}
	return pool[0], "closest in-stock alternative", true
}

func newNovelCartSwapCmd(flags *rootFlags) *cobra.Command {
	var cheaper bool
	cmd := &cobra.Command{
		Use:   "swap <line-id|name>",
		Short: "Replace a cart line with an in-stock (or, with --cheaper, lower price-per-unit) alternative, own brand first",
		Long: "Finds a substitute for one cart line from search results, then removes the old line and adds the new product at the same quantity. " +
			"Without --cheaper it looks for the closest in-stock alternative (use when 'cart check' flags a line out of stock).",
		Example:     "  elcorteingles-supermercado-pp-cli cart swap leite --cheaper --dry-run",
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "live", "pp:happy-args": "line=leite;--cheaper", "pp:verified-by-proof": "cart-swap-lifecycle.md"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if harnessDryRun(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "cart swap")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<line-id|name> is required; see 'cart show'"))
			}
			c, err := eciClient(flags)
			if err != nil {
				return err
			}
			cart, err := eciGetCart(cmd.Context(), c)
			if err != nil {
				return eciErr(err)
			}
			line, err := findCartLine(cart, strings.Join(args, " "))
			if err != nil {
				return err
			}
			query := line.Category
			if query == "" || !cheaper {
				query = line.Description
			}
			cands, err := eciSearch(cmd.Context(), c, query, 1)
			if err != nil {
				return eciErr(err)
			}
			db := ledger(cmd)
			defer closeLedger(db)
			recordProducts(db, cands)
			refs := make([]string, 0, len(cands))
			for _, p := range cands {
				refs = append(refs, p.SalesRef)
			}
			stock, serr := eciStock(cmd.Context(), c, refs)
			if serr != nil {
				return eciErr(fmt.Errorf("checking stock for alternatives: %w", serr))
			}
			inStock := func(p eciProduct) bool { s, ok := stock[p.SalesRef]; return ok && s.Available }
			to, reason, found := pickSubstitute(line, cands, cheaper, inStock)
			plan := swapPlan{From: line, Qty: line.Qty, DryRun: flags.dryRun}
			if !found {
				plan.Reason = "no suitable alternative found"
				return printJSONOrLine(cmd, flags, plan, "keep "+line.Description+": "+plan.Reason)
			}
			plan.To, plan.Reason = &to, reason
			plan.Qty, _ = normalizeQty(itemRequest{Qty: line.Qty}, to)
			if !flags.dryRun {
				if err := eciAddToCart(cmd.Context(), c, to, plan.Qty); err != nil {
					return eciErr(fmt.Errorf("adding %s: %w", to.Description, err))
				}
				// Line ids are positional; re-read the cart to delete the old line by product.
				fresh, err := eciGetCart(cmd.Context(), c)
				if err != nil {
					return eciErr(fmt.Errorf("added %s but could not re-read the cart to remove %s: %w", to.Description, line.Description, err))
				}
				oldID := ""
				for _, l := range fresh.Lines {
					if l.ProductID == line.ProductID && l.SalesRef == line.SalesRef {
						oldID = l.LineID
						break
					}
				}
				if oldID == "" {
					return eciErr(fmt.Errorf("added %s but %s is no longer in the cart", to.Description, line.Description))
				}
				if err := eciDeleteCartLine(cmd.Context(), c, oldID); err != nil {
					return eciErr(fmt.Errorf("added %s but could not remove %s: %w", to.Description, line.Description, err))
				}
				recordEvent(db, to, plan.Qty, "cart")
				plan.Done = true
			}
			return printJSONOrLine(cmd, flags, plan, fmt.Sprintf("swap %s → %s (%s)", line.Description, to.Description, reason))
		},
	}
	cmd.Flags().BoolVar(&cheaper, "cheaper", false, "Only accept alternatives with a lower price per unit (own brand preferred)")
	return cmd
}
