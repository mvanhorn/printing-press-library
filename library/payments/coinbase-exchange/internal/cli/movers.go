// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored novel command: rank every product by 24h move or notional.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type moverRow struct {
	ProductID   string  `json:"product_id"`
	Base        string  `json:"base"`
	Quote       string  `json:"quote"`
	Last        float64 `json:"last"`
	Open        float64 `json:"open"`
	High        float64 `json:"high"`
	Low         float64 `json:"low"`
	ChangePct   float64 `json:"change_pct"`
	VolumeBase  float64 `json:"volume_base"`
	VolumeQuote float64 `json:"volume_quote"`
	Status      string  `json:"status"`
}

// rankMovers joins stats with product metadata, filters and sorts.
func rankMovers(stats map[string]productStats, products []productMeta, quote, by string, minVolume float64, ascending bool, includeDisabled bool, limit int) []moverRow {
	meta := map[string]productMeta{}
	for _, p := range products {
		meta[p.ID] = p
	}
	rows := make([]moverRow, 0)
	for _, id := range sortedKeys(stats) {
		s := stats[id]
		m, known := meta[id]
		base, q := m.BaseCurrency, m.QuoteCurrency
		if !known {
			parts := strings.SplitN(id, "-", 2)
			if len(parts) == 2 {
				base, q = parts[0], parts[1]
			}
		}
		if quote != "" && !strings.EqualFold(q, quote) {
			continue
		}
		if known && !includeDisabled && (m.TradingDisabled || m.Status == "delisted") {
			continue
		}
		open, last := num(s.Stats24h.Open), num(s.Stats24h.Last)
		if last <= 0 {
			continue
		}
		vol := num(s.Stats24h.Volume)
		notional := vol * last
		if notional < minVolume {
			continue
		}
		rows = append(rows, moverRow{
			ProductID:   id,
			Base:        base,
			Quote:       q,
			Last:        last,
			Open:        open,
			High:        num(s.Stats24h.High),
			Low:         num(s.Stats24h.Low),
			ChangePct:   round(changePct(open, last), 3),
			VolumeBase:  vol,
			VolumeQuote: round(notional, 2),
			Status:      m.Status,
		})
	}
	key := func(r moverRow) float64 {
		switch by {
		case "volume":
			return r.VolumeQuote
		case "abs-change":
			return math.Abs(r.ChangePct)
		default:
			return r.ChangePct
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if ascending {
			return key(rows[i]) < key(rows[j])
		}
		return key(rows[i]) > key(rows[j])
	})
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return rows
}

func newNovelMoversCmd(flags *rootFlags) *cobra.Command {
	var flagQuote string
	var flagBy string
	var flagLimit int
	var flagMinVolume float64
	var flagAsc bool
	var flagIncludeDisabled bool

	cmd := &cobra.Command{
		Use:   "movers",
		Short: "Rank every active trading pair by 24h percent change or quote-currency volume",
		Long: `Rank every Coinbase Exchange pair by 24h percent change, absolute change, or
24h traded notional in the quote currency, using two calls (/products/stats and
/products) instead of one ticker per pair.

Use this command to rank or filter all pairs by move or traded notional.
Do NOT use this command for raw per-product stats; use 'products stats-all' instead.`,
		Example: strings.Trim(`
  coinbase-exchange-pp-cli movers --quote USD --by change --limit 10 --agent
  coinbase-exchange-pp-cli movers --quote USD --by volume --limit 5
  coinbase-exchange-pp-cli movers --quote USDC --asc --min-volume 100000`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "movers")
			}
			switch flagBy {
			case "change", "volume", "abs-change":
			default:
				return usageErr(fmt.Errorf("--by must be change, abs-change or volume (got %q)", flagBy))
			}
			if flagLimit < 0 {
				return usageErr(fmt.Errorf("--limit must be >= 0"))
			}
			if math.IsNaN(flagMinVolume) || math.IsInf(flagMinVolume, 0) || flagMinVolume < 0 {
				return usageErr(fmt.Errorf("--min-volume must be a finite number >= 0"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			stats, err := fetchAllStats(ctx, flags)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			products, _, err := fetchProducts(ctx, flags, false)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			rows := rankMovers(stats, products, flagQuote, flagBy, flagMinVolume, flagAsc, flagIncludeDisabled, flagLimit)
			return emitRows(cmd, flags, rows, "No products matched the filters.")
		},
	}
	cmd.Flags().StringVar(&flagQuote, "quote", "", "Only include pairs quoted in this currency, for example USD, USDC or EUR")
	cmd.Flags().StringVar(&flagBy, "by", "change", "Ranking key: change (24h %), abs-change (largest absolute %), or volume (24h quote notional)")
	cmd.Flags().IntVar(&flagLimit, "limit", 20, "Maximum rows to return (0 for all)")
	cmd.Flags().Float64Var(&flagMinVolume, "min-volume", 0, "Skip pairs whose 24h quote-currency notional is below this amount")
	cmd.Flags().BoolVar(&flagAsc, "asc", false, "Sort ascending (biggest losers or smallest volume first)")
	cmd.Flags().BoolVar(&flagIncludeDisabled, "include-disabled", false, "Include pairs with trading disabled or delisted")
	return cmd
}
