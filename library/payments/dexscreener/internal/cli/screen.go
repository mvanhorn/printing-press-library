// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: live pair search with thresholds and sorting.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type screenFilter struct {
	Chain        string
	MinLiquidity float64
	MinVolume    float64
	MaxAge       time.Duration
	MinBuyRatio  float64
	Sort         string
	Limit        int
}

type screenView struct {
	Query        string       `json:"query"`
	Pairs        []dexPairRow `json:"pairs"`
	ScannedPairs int          `json:"scanned_pairs"`
	Matched      int          `json:"matched"`
	SuspectPairs int          `json:"suspect_pairs,omitempty"`
	Note         string       `json:"note,omitempty"`
}

// Suspect-pair heuristics. Search results often include copycat tokens that
// reuse a real symbol and park large, untraded liquidity to look important.
const (
	suspectMinLiquidity   = 10000.0 // below this, low volume is ordinary
	suspectMinTurnover    = 0.0001  // 24h volume / liquidity
	suspectPriceDeviation = 0.25    // vs median price for the same symbol
)

// flagSuspectRows marks rows whose liquidity is not traded or whose price is
// far from the median for the same symbol in this result set.
func flagSuspectRows(rows []dexPairRow) {
	bySymbol := map[string][]float64{}
	for _, r := range rows {
		if r.PriceUSD > 0 {
			k := strings.ToUpper(r.BaseSymbol)
			bySymbol[k] = append(bySymbol[k], r.PriceUSD)
		}
	}
	medians := map[string]float64{}
	for k, prices := range bySymbol {
		if len(prices) < 3 {
			continue
		}
		sorted := append([]float64(nil), prices...)
		sort.Float64s(sorted)
		medians[k] = sorted[len(sorted)/2]
	}
	for i := range rows {
		r := &rows[i]
		r.Suspect = nil
		if r.LiquidityUSD >= suspectMinLiquidity && r.VolumeH24 < r.LiquidityUSD*suspectMinTurnover {
			r.Suspect = append(r.Suspect, "untraded-liquidity")
		}
		if m, ok := medians[strings.ToUpper(r.BaseSymbol)]; ok && m > 0 && r.PriceUSD > 0 {
			if math.Abs(r.PriceUSD-m)/m > suspectPriceDeviation {
				r.Suspect = append(r.Suspect, "price-outlier")
			}
		}
	}
}

var screenSortKeys = map[string]func(r dexPairRow) float64{
	"liquidity":  func(r dexPairRow) float64 { return r.LiquidityUSD },
	"volume":     func(r dexPairRow) float64 { return r.VolumeH24 },
	"change-h1":  func(r dexPairRow) float64 { return floatOr(r.ChangeH1, -1e18) },
	"change-h24": func(r dexPairRow) float64 { return floatOr(r.ChangeH24, -1e18) },
	"buy-ratio":  func(r dexPairRow) float64 { return floatOr(r.BuyRatioH24, -1) },
	// Newest first: smaller age sorts higher, unknown age last.
	"age": func(r dexPairRow) float64 {
		if r.AgeHours == nil {
			return -1e18
		}
		return -*r.AgeHours
	},
}

func applyScreen(pairs []dexPair, f screenFilter, now time.Time) []dexPairRow {
	rows := []dexPairRow{}
	for _, p := range pairs {
		if f.Chain != "" && !strings.EqualFold(p.ChainID, f.Chain) {
			continue
		}
		row := newDexPairRow(p, now)
		if row.LiquidityUSD < f.MinLiquidity || row.VolumeH24 < f.MinVolume {
			continue
		}
		if f.MaxAge > 0 && (row.AgeHours == nil || *row.AgeHours > f.MaxAge.Hours()) {
			continue
		}
		if f.MinBuyRatio > 0 && floatOr(row.BuyRatioH24, -1) < f.MinBuyRatio {
			continue
		}
		rows = append(rows, row)
	}
	key := screenSortKeys[f.Sort]
	if key == nil {
		key = screenSortKeys["liquidity"]
	}
	flagSuspectRows(rows)
	// Suspect pairs (copycats, untraded liquidity, off-median price) sort after
	// clean pairs so the top results are the real, traded markets.
	sort.SliceStable(rows, func(i, j int) bool {
		si, sj := len(rows[i].Suspect) > 0, len(rows[j].Suspect) > 0
		if si != sj {
			return !si
		}
		return key(rows[i]) > key(rows[j])
	})
	if f.Limit > 0 && len(rows) > f.Limit {
		rows = rows[:f.Limit]
	}
	return rows
}

func newNovelScreenCmd(flags *rootFlags) *cobra.Command {
	var f screenFilter
	cmd := &cobra.Command{
		Use:   "screen [query]",
		Short: "Search pairs and keep only those above liquidity, volume, age or buy-ratio thresholds.",
		Long: strings.Trim(`
Run a live DEX Screener pair search, then filter and sort the results by
liquidity, 24h volume, pair age and 24h buy ratio, which the search endpoint
itself cannot do. One search returns at most about 30 pairs.

Pairs with large but untraded liquidity, or a price far from the median for the
same symbol, are marked in a "suspect" field and sorted after clean pairs; these
are usually copycat tokens reusing a real symbol. Compare baseAddress to confirm.

Use this command to find live pairs matching a name, symbol or address with thresholds.
Do NOT use it to query previously synced data; use 'search' for local full-text.
Do NOT use it to discover newly promoted tokens without a query; use 'fresh' instead.`, "\n"),
		Example: strings.Trim(`
  dexscreener-pp-cli screen WETH --min-liquidity 100000 --sort volume --agent
  dexscreener-pp-cli screen PEPE --chain ethereum --max-pair-age 72h --min-buy-ratio 0.55`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "query=WETH;--min-liquidity=10000",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) && requiredInputWaived() {
				return writeDryRun(cmd.OutOrStdout(), flags, "screen")
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			if query == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("screen needs a search query, e.g. screen WETH"))
			}
			if _, ok := screenSortKeys[f.Sort]; !ok {
				return usageErr(fmt.Errorf("--sort must be one of liquidity, volume, change-h1, change-h24, buy-ratio, age; got %q", f.Sort))
			}
			if f.MinLiquidity < 0 || f.MinVolume < 0 || f.MaxAge < 0 || f.Limit < 0 || f.MinBuyRatio < 0 || f.MinBuyRatio > 1 {
				return usageErr(fmt.Errorf("thresholds must be non-negative and --min-buy-ratio must be between 0 and 1"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "screen")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			raw, err := dexGet(ctx, c, "/latest/dex/search", map[string]string{"q": query})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			pairs, err := decodeDexPairs(raw)
			if err != nil {
				return err
			}
			rows := applyScreen(pairs, f, time.Now())
			view := screenView{Query: query, Pairs: rows, ScannedPairs: len(pairs), Matched: len(rows)}
			for _, r := range rows {
				if len(r.Suspect) > 0 {
					view.SuspectPairs++
				}
			}
			if len(rows) == 0 {
				view.Note = fmt.Sprintf("scanned %d pairs from one search without a match; loosen the thresholds or try a more specific query", len(pairs))
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				if len(rows) == 0 {
					fmt.Fprintln(cmd.OutOrStdout(), view.Note)
					return nil
				}
				return printAutoTable(cmd.OutOrStdout(), rowsToMaps(rows))
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "suspect", "buyRatioH24", "ageHours")
		},
	}
	cmd.Flags().StringVar(&f.Chain, "chain", "", "Only keep pairs on this chain id (solana, ethereum, base, bsc, ...)")
	cmd.Flags().Float64Var(&f.MinLiquidity, "min-liquidity", 0, "Minimum USD liquidity")
	cmd.Flags().Float64Var(&f.MinVolume, "min-volume", 0, "Minimum 24h USD volume")
	cmd.Flags().DurationVar(&f.MaxAge, "max-pair-age", 0, "Only pairs created within this window (e.g. 6h, 72h)")
	cmd.Flags().Float64Var(&f.MinBuyRatio, "min-buy-ratio", 0, "Minimum 24h buys/(buys+sells), 0 to 1")
	cmd.Flags().StringVar(&f.Sort, "sort", "liquidity", "Sort by liquidity, volume, change-h1, change-h24, buy-ratio or age")
	cmd.Flags().IntVar(&f.Limit, "limit", 20, "Maximum pairs to return")
	return cmd
}
