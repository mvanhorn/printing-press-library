// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type bookSummary struct {
	Symbol       string         `json:"symbol"`
	LastUpdateID int64          `json:"last_update_id"`
	BestBid      float64        `json:"best_bid"`
	BestAsk      float64        `json:"best_ask"`
	Mid          float64        `json:"mid"`
	Spread       float64        `json:"spread"`
	SpreadBps    float64        `json:"spread_bps"`
	Levels       int            `json:"levels_per_side"`
	Bands        []bookBand     `json:"bands"`
	Fills        []fillEstimate `json:"fills,omitempty"`
}

var validDepthLimits = map[int]bool{5: true, 10: true, 20: true, 50: true, 100: true, 500: true, 1000: true, 5000: true}

func parseBands(s string) ([]float64, error) {
	out := []float64{}
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		f, err := strconv.ParseFloat(p, 64)
		if err != nil || f <= 0 {
			return nil, fmt.Errorf("--bands value %q must be a positive percent", p)
		}
		out = append(out, f)
	}
	return out, nil
}

func summarizeBook(symbol string, b orderBook, bands []float64, notional float64) (bookSummary, bool) {
	mid, spread, ok := bookMid(b)
	if !ok {
		return bookSummary{Symbol: symbol}, false
	}
	s := bookSummary{Symbol: symbol, LastUpdateID: b.LastUpdateID, BestBid: b.Bids[0].Price, BestAsk: b.Asks[0].Price, Mid: mid, Spread: spread, SpreadBps: spread / mid * 10000, Levels: len(b.Bids), Bands: make([]bookBand, 0, len(bands))}
	for _, p := range bands {
		s.Bands = append(s.Bands, bandLiquidity(b, p))
	}
	if notional > 0 {
		s.Fills = []fillEstimate{estimateFill(b, "buy", notional), estimateFill(b, "sell", notional)}
	}
	return s, true
}

func newNovelBookCmd(flags *rootFlags) *cobra.Command {
	var bandsStr string
	var notional float64
	var limit int

	cmd := &cobra.Command{
		Use:   "book [symbol]",
		Short: "Spread, mid, liquidity within each percent band of mid, imbalance, and slippage for a given order size.",
		Long: "Fetch one order-book depth snapshot and compute mid, spread in basis points, bid/ask quote liquidity within each percent band of mid, imbalance, and the average fill price and slippage for a market order of --notional quote currency on each side.\n\n" +
			"Use this command for a detailed order-book liquidity breakdown of one symbol (bands, slippage for a size). Do NOT use this command for a quick price/change/liquidity overview; use 'pulse' instead.\n\n" +
			"Depth weight by --limit: 5-100 costs 5, 500 costs 25, 1000 costs 50, 5000 costs 250. Without --limit the command fetches 1000 levels and deepens once to 5000 when the widest band is not covered; bands still beyond the ladder are marked truncated (lower bounds).",
		Example: strings.Trim(`
  binance-pp-cli book BTCUSDT
  binance-pp-cli book BTCUSDT --bands 0.5,1,2 --notional 50000 --agent
  binance-pp-cli book ETHUSDT --limit 5000 --bands 5`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "symbol=BTCUSDT;--notional=10000"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "book")
			}
			syms := normalizeSymbols(args)
			if len(syms) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("book takes exactly one symbol, e.g. BTCUSDT"))
			}
			auto := !cmd.Flags().Changed("limit")
			if !validDepthLimits[limit] {
				return usageErr(fmt.Errorf("--limit must be one of 5, 10, 20, 50, 100, 500, 1000, 5000"))
			}
			bands, err := parseBands(bandsStr)
			if err != nil {
				return usageErr(err)
			}
			if notional < 0 {
				return usageErr(fmt.Errorf("--notional must not be negative"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			b, err := fetchOrderBook(cmd.Context(), c, syms[0], limit)
			if err != nil {
				return marketErr(cmd.OutOrStdout(), err, flags)
			}
			// Without an explicit --limit, deepen once to 5000 levels when the
			// widest band runs past the fetched ladder.
			if auto && limit < 5000 && len(bands) > 0 {
				widest := bands[0]
				for _, p := range bands {
					if p > widest {
						widest = p
					}
				}
				if bandLiquidity(b, widest).Truncated {
					if deeper, derr := fetchOrderBook(cmd.Context(), c, syms[0], 5000); derr == nil {
						b = deeper
					} else {
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: deeper depth fetch failed (%v); bands beyond %d levels are lower bounds\n", derr, limit)
					}
				}
			}
			s, ok := summarizeBook(syms[0], b, bands, notional)
			if !ok {
				return fmt.Errorf("order book for %s is empty on one side", syms[0])
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), s, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s  bid %g  ask %g  mid %g  spread %g (%.2f bps)\n", s.Symbol, s.BestBid, s.BestAsk, s.Mid, s.Spread, s.SpreadBps)
			for _, bd := range s.Bands {
				trunc := ""
				if bd.Truncated {
					trunc = " (book depth reached; lower bound, raise --limit)"
				}
				fmt.Fprintf(w, "  within %g%%: bids %.0f  asks %.0f  imbalance %+.2f%s\n", bd.Pct, bd.BidQuote, bd.AskQuote, bd.Imbalance, trunc)
			}
			for _, f := range s.Fills {
				fmt.Fprintf(w, "  %s %.0f: avg %g  worst %g  slippage %.2f bps  filled %v\n", f.Side, f.Notional, f.AvgPrice, f.WorstPrice, f.SlippageBps, f.FullyFilled)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&bandsStr, "bands", "0.1,0.5,1", "Comma-separated percent distances from mid to sum liquidity within")
	cmd.Flags().Float64Var(&notional, "notional", 0, "Quote-currency order size to estimate fill price and slippage for (0 skips)")
	cmd.Flags().IntVar(&limit, "limit", 1000, "Depth levels per side: 5, 10, 20, 50, 100, 500, 1000, or 5000 (default auto: 1000, deepened to 5000 if the widest band needs it)")
	return cmd
}
