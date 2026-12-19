// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/commerce/asin/internal/store"
)

type dropRow struct {
	ProductID   string   `json:"product_id"`
	ASIN        string   `json:"asin"`
	Marketplace string   `json:"marketplace"`
	Title       string   `json:"title"`
	Currency    string   `json:"currency"`
	Price       *float64 `json:"price"`
	FirstPrice  *float64 `json:"first_price"`
	LowestPrice *float64 `json:"lowest_price"`
	TargetPrice *float64 `json:"target_price"`
	DropPct     *float64 `json:"drop_pct"`
	VsLowPct    *float64 `json:"vs_low_pct"`
	BelowTarget bool     `json:"below_target"`
	BackInStock bool     `json:"back_in_stock"`
	InStock     *bool    `json:"in_stock"`
	Broken      bool     `json:"broken"`
	LastError   string   `json:"last_error,omitempty"`
	Paused      bool     `json:"paused"`
	Signals     []string `json:"signals"`
	LastChecked string   `json:"last_checked_at,omitempty"`
	RestockedAt string   `json:"restocked_at,omitempty"`
}

type dropsView struct {
	Products        []dropRow `json:"products"`
	Matched         int       `json:"matched"`
	ScannedProducts int       `json:"scanned_products"`
	Filters         []string  `json:"filters"`
	Note            string    `json:"note,omitempty"`
}

type dropsOptions struct {
	belowTarget, backInStock, broken bool
	nearLow                          float64
	nearLowSet                       bool
	minDrop                          float64
	sortBy, marketplace              string
	since                            time.Duration
	limit                            int
}

// dropFilters lists the active filters, [] when there are none.
func dropFilters(o dropsOptions) []string {
	f := []string{}
	if o.belowTarget {
		f = append(f, "below-target")
	}
	if o.nearLowSet {
		f = append(f, fmt.Sprintf("near-low<=%g%%", o.nearLow))
	}
	if o.backInStock {
		f = append(f, "back-in-stock")
	}
	if o.broken {
		f = append(f, "broken")
	}
	if o.minDrop > 0 {
		f = append(f, fmt.Sprintf("drop>=%g%%", o.minDrop))
	}
	return f
}

// backInStock reports whether the newest stock read is in stock and an
// earlier read inside the window was out of stock.
func backInStock(pts []pricePoint) (bool, string) {
	var last *pricePoint
	for i := len(pts) - 1; i >= 0; i-- {
		if pts[i].InStock != nil {
			last = &pts[i]
			break
		}
	}
	if last == nil || !*last.InStock {
		return false, ""
	}
	for i := len(pts) - 1; i >= 0; i-- {
		if pts[i].InStock != nil && !*pts[i].InStock {
			return true, last.CheckedAt
		}
	}
	return false, ""
}

func pctChange(from, to *float64) *float64 {
	if from == nil || to == nil || *from <= 0 {
		return nil
	}
	return f64(round2((*from - *to) / *from * 100))
}

// buildDropRows ranks products; points maps product_id to stored points.
func buildDropRows(products []productDoc, points map[string][]pricePoint, o dropsOptions) dropsView {
	view := dropsView{ScannedProducts: len(products), Products: []dropRow{}, Filters: dropFilters(o)}
	anyFilter := o.belowTarget || o.nearLowSet || o.backInStock || o.broken
	for _, p := range products {
		if o.marketplace != "" && p.Marketplace != o.marketplace {
			continue
		}
		r := dropRow{ProductID: p.ProductID, ASIN: p.ASIN, Marketplace: p.Marketplace, Title: p.title(), Currency: p.currency(),
			Price: p.Price, FirstPrice: p.FirstPrice, LowestPrice: p.LowestPrice, TargetPrice: p.TargetPrice, InStock: p.InStock, Paused: p.paused()}
		if p.LastCheckedAt != nil {
			r.LastChecked = *p.LastCheckedAt
		}
		if p.Price != nil {
			if d := pctChange(p.FirstPrice, p.Price); d != nil {
				r.DropPct = d
			}
			if p.LowestPrice != nil && *p.LowestPrice > 0 {
				r.VsLowPct = f64(round2((*p.Price - *p.LowestPrice) / *p.LowestPrice * 100))
			}
			r.BelowTarget = p.TargetPrice != nil && *p.Price <= *p.TargetPrice
		}
		r.BackInStock, r.RestockedAt = backInStock(points[p.ProductID])
		if p.LastError != nil && *p.LastError != "" {
			r.Broken, r.LastError = true, *p.LastError
		}
		if r.DropPct != nil && *r.DropPct > 0 {
			r.Signals = append(r.Signals, fmt.Sprintf("down %.1f%%", *r.DropPct))
		}
		if r.VsLowPct != nil && *r.VsLowPct <= 0.0001 {
			r.Signals = append(r.Signals, "at lowest")
		}
		if r.BelowTarget {
			r.Signals = append(r.Signals, "below target")
		}
		if r.BackInStock {
			r.Signals = append(r.Signals, "back in stock")
		}
		if r.Broken {
			r.Signals = append(r.Signals, "check failing: "+r.LastError)
		}
		if r.Signals == nil {
			r.Signals = []string{}
		}
		if anyFilter {
			keep := (o.belowTarget && r.BelowTarget) || (o.backInStock && r.BackInStock) || (o.broken && r.Broken) ||
				(o.nearLowSet && r.VsLowPct != nil && *r.VsLowPct <= o.nearLow)
			if !keep {
				continue
			}
		}
		if o.minDrop > 0 && (r.DropPct == nil || *r.DropPct < o.minDrop) {
			continue
		}
		view.Products = append(view.Products, r)
	}
	sortDropRows(view.Products, o.sortBy)
	view.Matched = len(view.Products)
	if o.limit > 0 && len(view.Products) > o.limit {
		view.Products = view.Products[:o.limit]
	}
	return view
}

func sortDropRows(rows []dropRow, by string) {
	val := func(r dropRow) (float64, bool) {
		switch by {
		case "vs-low":
			if r.VsLowPct == nil {
				return 0, false
			}
			return -*r.VsLowPct, true // closest to the low first
		case "price":
			if r.Price == nil {
				return 0, false
			}
			return -*r.Price, true // cheapest first
		default:
			if r.DropPct == nil {
				return 0, false
			}
			return *r.DropPct, true // biggest drop first
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, aok := val(rows[i])
		b, bok := val(rows[j])
		if aok != bok {
			return aok
		}
		if a != b {
			return a > b
		}
		return rows[i].ASIN < rows[j].ASIN
	})
}

// pointsByProduct loads stored points for each product (drain-first: one
// query per product after the product list was read and closed).
func pointsByProduct(ctx context.Context, db *store.Store, products []productDoc, since time.Time) (map[string][]pricePoint, error) {
	out := map[string][]pricePoint{}
	for _, p := range products {
		pts, err := storedPoints(ctx, db, p.ASIN, p.Marketplace, since)
		if err != nil {
			return nil, err
		}
		out[p.ProductID] = pts
	}
	return out, nil
}

func newNovelDropsCmd(flags *rootFlags) *cobra.Command {
	var o dropsOptions
	var flagSince string

	cmd := &cobra.Command{
		Use:   "drops",
		Short: "Rank every tracked product by how far it dropped, how close it is to its lowest price, and whether it is below target or back in stock.",
		Long: `Use this command to rank and combine drop signals across the whole watchlist.
Do NOT use it for one server-side tab page; use 'products list --filter'
instead.

Reads the local watchlist (filled by 'asin-pp-cli sync --resources products'
and by every products, history and offers command) and needs no request:
drop_pct is the fall since the first check, vs_low_pct the distance to the
lowest price seen, below_target compares with target_price, back_in_stock
means the newest stored read is in stock after an out-of-stock read inside
--since, and broken lists products whose last check failed. Filter flags
combine with OR; without one, every product is ranked.`,
		Example: strings.Trim(`
  asin-pp-cli drops
  asin-pp-cli drops --near-low 5 --sort vs-low --agent
  asin-pp-cli drops --below-target --back-in-stock --json --select products.asin,products.title,products.signals`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "drops")
			}
			if len(args) > 0 {
				return usageErr(fmt.Errorf("drops takes no arguments; filter with --below-target, --near-low, --back-in-stock or --broken"))
			}
			switch o.sortBy {
			case "drop", "vs-low", "price":
			default:
				return usageErr(fmt.Errorf("invalid --sort %q: use drop, vs-low or price", o.sortBy))
			}
			if o.marketplace != "" {
				m, err := normalizeMarketplace(o.marketplace)
				if err != nil {
					return err
				}
				o.marketplace = m
			}
			o.nearLowSet = cmd.Flags().Changed("near-low")
			if o.nearLowSet && o.nearLow < 0 {
				return usageErr(fmt.Errorf("--near-low is a percentage of 0 or more"))
			}
			d, err := parseSinceDays(flagSince)
			if err != nil {
				return err
			}
			o.since = d
			db := asStoreIfPresent(cmd.Context())
			if db == nil {
				view := dropsView{Products: []dropRow{}, Filters: dropFilters(o), Note: "no local watchlist yet; run 'asin-pp-cli sync --resources products' first"}
				return emitView(cmd, flags, view, []map[string]any{}, dropColumns, view.Note)
			}
			if !hintIfUnsynced(cmd, db, "products") {
				hintIfStale(cmd, db, "products", flags.maxAge)
			}
			products, err := localProducts(cmd.Context(), db)
			if err != nil {
				return fmt.Errorf("reading the local watchlist: %w", err)
			}
			points, err := pointsByProduct(cmd.Context(), db, products, time.Now().Add(-o.since))
			if err != nil {
				return fmt.Errorf("reading stored prices: %w", err)
			}
			view := buildDropRows(products, points, o)
			if len(products) == 0 {
				view.Note = "the local watchlist is empty; run 'asin-pp-cli sync --resources products' or add products with 'asin-pp-cli watch add'"
			} else if view.Matched == 0 {
				view.Note = fmt.Sprintf("none of the %d tracked products matches %s", len(products), strings.Join(view.Filters, ", "))
			}
			rows := make([]map[string]any, 0, len(view.Products))
			for _, r := range view.Products {
				rows = append(rows, map[string]any{"asin": r.ASIN, "marketplace": r.Marketplace, "title": r.Title,
					"price": fmtMoney(r.Price, r.Currency), "drop_pct": nullable(r.DropPct), "vs_low_pct": nullable(r.VsLowPct),
					"target": nullable(r.TargetPrice), "signals": strings.Join(r.Signals, "; "), "product_id": r.ProductID})
			}
			return emitView(cmd, flags, view, rows, dropColumns, view.Note)
		},
	}
	cmd.Flags().BoolVar(&o.belowTarget, "below-target", false, "Only products at or below their target price")
	cmd.Flags().Float64Var(&o.nearLow, "near-low", 0, "Only products within this % of their lowest price (0 = at the lowest)")
	cmd.Flags().BoolVar(&o.backInStock, "back-in-stock", false, "Only products back in stock after an out-of-stock read inside --since")
	cmd.Flags().BoolVar(&o.broken, "broken", false, "Only products whose last check failed (last_error)")
	cmd.Flags().Float64Var(&o.minDrop, "min-drop", 0, "Only products down at least this % since their first check")
	cmd.Flags().StringVar(&o.sortBy, "sort", "drop", "Order: drop (biggest fall first), vs-low (closest to the low first) or price (cheapest first)")
	cmd.Flags().StringVar(&o.marketplace, "marketplace", "", "Only products on this Amazon store, such as com or de")
	cmd.Flags().StringVar(&flagSince, "since", "7d", "Window for back-in-stock detection, in days (such as 7d)")
	cmd.Flags().IntVar(&o.limit, "limit", 50, "Maximum products to print (0 = all)")
	return cmd
}

var dropColumns = []string{"asin", "marketplace", "title", "price", "drop_pct", "vs_low_pct", "target", "signals", "product_id"}

// parseSinceDays parses "7d", "7" or a Go duration such as "36h".
func parseSinceDays(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 7 * 24 * time.Hour, nil
	}
	if n, err := strconv.Atoi(strings.TrimSuffix(s, "d")); err == nil {
		if n < 1 || n > 3650 {
			return 0, usageErr(fmt.Errorf("invalid --since %q: use 1 to 3650 days", s))
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}
	if d, err := time.ParseDuration(s); err == nil && d > 0 && d <= 3650*24*time.Hour {
		return d, nil
	}
	return 0, usageErr(fmt.Errorf("invalid --since %q: use days such as 7d, or a duration such as 36h", s))
}
