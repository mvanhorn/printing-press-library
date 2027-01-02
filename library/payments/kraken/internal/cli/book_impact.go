// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/spf13/cobra"
)

type impactReport struct {
	Pair              string  `json:"pair"`
	Side              string  `json:"side"`
	RequestedBase     float64 `json:"requested_base,omitempty"`
	RequestedNotional float64 `json:"requested_notional,omitempty"`
	FilledBase        float64 `json:"filled_base"`
	FilledQuote       float64 `json:"filled_quote"`
	AvgPrice          float64 `json:"avg_price"`
	BestPrice         float64 `json:"best_price"`
	WorstPrice        float64 `json:"worst_price"`
	Mid               float64 `json:"mid"`
	SlippageBpsVsMid  float64 `json:"slippage_bps_vs_mid"`
	SlippageBpsVsBest float64 `json:"slippage_bps_vs_best"`
	LevelsConsumed    int     `json:"levels_consumed"`
	InsufficientDepth bool    `json:"insufficient_depth"`
	Note              string  `json:"note"`
}

// computeImpact walks one side of the book for a base size or a quote notional.
// Buys consume asks; sells consume bids. Slippage is signed so a worse fill is positive.
func computeImpact(b *parsedBook, side string, size, notional float64) impactReport {
	levels := b.Asks
	if side == "sell" {
		levels = b.Bids
	}
	mid := (b.Bids[0].Price + b.Asks[0].Price) / 2
	r := impactReport{Pair: b.Pair, Side: side, RequestedBase: size, RequestedNotional: notional,
		BestPrice: levels[0].Price, Mid: round(mid, 8), Note: "estimate from the current public order book; no order placed"}
	for _, l := range levels {
		take := l.Volume
		if size > 0 {
			if rem := size - r.FilledBase; take > rem {
				take = rem
			}
		} else if l.Price <= 0 {
			continue
		} else if rem := notional - r.FilledQuote; take*l.Price > rem {
			take = rem / l.Price
		}
		if take <= 0 {
			break
		}
		r.FilledBase += take
		r.FilledQuote += take * l.Price
		r.WorstPrice = l.Price
		r.LevelsConsumed++
		if (size > 0 && r.FilledBase >= size-1e-12) || (size == 0 && r.FilledQuote >= notional-1e-9) {
			break
		}
	}
	if (size > 0 && r.FilledBase < size-1e-12) || (size == 0 && r.FilledQuote < notional-1e-9) {
		r.InsufficientDepth = true
	}
	if r.FilledBase > 0 {
		r.AvgPrice = r.FilledQuote / r.FilledBase
		sign := 1.0
		if side == "sell" {
			sign = -1.0
		}
		if mid > 0 {
			r.SlippageBpsVsMid = round(sign*(r.AvgPrice-mid)/mid*1e4, 3)
		}
		if r.BestPrice > 0 {
			r.SlippageBpsVsBest = round(sign*(r.AvgPrice-r.BestPrice)/r.BestPrice*1e4, 3)
		}
	}
	r.AvgPrice = round(r.AvgPrice, 8)
	r.FilledBase = round(r.FilledBase, 8)
	r.FilledQuote = round(r.FilledQuote, 8)
	return r
}

func newNovelBookImpactCmd(flags *rootFlags) *cobra.Command {
	var flagSide string
	var flagSize, flagNotional float64
	var flagCount int

	cmd := &cobra.Command{
		Use:   "impact <pair>",
		Short: "Estimate average fill price and slippage for a buy or sell of a given size without placing any order.",
		Long: "Use this command to estimate the average fill price and slippage for a given order size.\n" +
			"Do NOT use this command for overall liquidity or imbalance near the mid; use 'book depth' instead.",
		Example:     "  kraken-pp-cli book impact BTC/USD --side buy --size 2 --agent",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "pair=BTC/USD;--size=0.5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				if dryRunOK(flags) || requiredInputWaived() {
					return writeDryRun(cmd.OutOrStdout(), flags, "book impact")
				}
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pair is required, e.g. kraken-pp-cli book impact BTC/USD --side buy --size 1"))
			}
			side := strings.ToLower(flagSide)
			if side != "buy" && side != "sell" {
				return usageErr(fmt.Errorf("--side must be buy or sell"))
			}
			if flagSize < 0 || flagNotional < 0 || math.IsNaN(flagSize) || math.IsNaN(flagNotional) || math.IsInf(flagSize, 0) || math.IsInf(flagNotional, 0) {
				return usageErr(fmt.Errorf("--size and --notional must be positive numbers"))
			}
			if (flagSize > 0) == (flagNotional > 0) {
				return usageErr(fmt.Errorf("pass exactly one of --size (base units) or --notional (quote currency)"))
			}
			if flagCount < 1 || flagCount > 500 {
				return usageErr(fmt.Errorf("--count must be between 1 and 500"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "book impact "+normalizePairArg(args[0]))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			book, err := fetchBook(cmd.Context(), c, normalizePairArg(args[0]), flagCount)
			if err != nil {
				var se errShape
				if errors.As(err, &se) {
					return shapeErr(cmd, flags, map[string]any{}, se.err)
				}
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			return emitJSON(cmd, flags, computeImpact(book, side, flagSize, flagNotional))
		},
	}
	cmd.Flags().StringVar(&flagSide, "side", "buy", "Order side to simulate: buy (walks asks) or sell (walks bids)")
	cmd.Flags().Float64Var(&flagSize, "size", 0, "Order size in base units (e.g. 2 for 2 BTC)")
	cmd.Flags().Float64Var(&flagNotional, "notional", 0, "Order size in quote currency (e.g. 50000 for $50k)")
	cmd.Flags().IntVar(&flagCount, "count", 500, "Order book levels to fetch (1-500)")
	return cmd
}
