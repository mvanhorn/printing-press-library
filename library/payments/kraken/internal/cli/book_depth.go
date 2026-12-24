// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type depthBand struct {
	Pct        float64 `json:"pct"`
	BidBase    float64 `json:"bid_base"`
	BidQuote   float64 `json:"bid_quote"`
	AskBase    float64 `json:"ask_base"`
	AskQuote   float64 `json:"ask_quote"`
	Imbalance  float64 `json:"imbalance"`
	BidFloor   float64 `json:"bid_floor_price"`
	AskCeiling float64 `json:"ask_ceiling_price"`
}

type depthReport struct {
	Pair      string      `json:"pair"`
	BestBid   float64     `json:"best_bid"`
	BestAsk   float64     `json:"best_ask"`
	Mid       float64     `json:"mid"`
	Spread    float64     `json:"spread"`
	SpreadBps float64     `json:"spread_bps"`
	Levels    int         `json:"levels_fetched"`
	Bands     []depthBand `json:"bands"`
	Truncated bool        `json:"book_truncated"`
}

// computeDepth sums liquidity within each % band of mid. Imbalance is
// (bid_quote - ask_quote) / (bid_quote + ask_quote), in [-1, 1].
func computeDepth(b *parsedBook, bands []float64) depthReport {
	bestBid, bestAsk := b.Bids[0].Price, b.Asks[0].Price
	mid := (bestBid + bestAsk) / 2
	r := depthReport{Pair: b.Pair, BestBid: bestBid, BestAsk: bestAsk, Mid: round(mid, 8),
		Spread: round(bestAsk-bestBid, 8),
		Levels: len(b.Bids) + len(b.Asks)}
	if mid > 0 {
		r.SpreadBps = round((bestAsk-bestBid)/mid*1e4, 3)
	}
	for _, pct := range bands {
		floor := mid * (1 - pct/100)
		ceil := mid * (1 + pct/100)
		band := depthBand{Pct: pct, BidFloor: round(floor, 8), AskCeiling: round(ceil, 8)}
		for _, l := range b.Bids {
			if l.Price < floor {
				break
			}
			band.BidBase += l.Volume
			band.BidQuote += l.Volume * l.Price
		}
		for _, l := range b.Asks {
			if l.Price > ceil {
				break
			}
			band.AskBase += l.Volume
			band.AskQuote += l.Volume * l.Price
		}
		if b.Bids[len(b.Bids)-1].Price >= floor || b.Asks[len(b.Asks)-1].Price <= ceil {
			r.Truncated = true
		}
		if tot := band.BidQuote + band.AskQuote; tot > 0 {
			band.Imbalance = round((band.BidQuote-band.AskQuote)/tot, 4)
		}
		band.BidBase, band.AskBase = round(band.BidBase, 8), round(band.AskBase, 8)
		band.BidQuote, band.AskQuote = round(band.BidQuote, 8), round(band.AskQuote, 8)
		r.Bands = append(r.Bands, band)
	}
	return r
}

func parseBands(s string) ([]float64, error) {
	var out []float64
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(part), "%"))
		if part == "" {
			continue
		}
		v, err := strconv.ParseFloat(part, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 50 {
			return nil, fmt.Errorf("invalid band %q: use percentages between 0 and 50 like 0.1,0.5,1", part)
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("--bands needs at least one percentage")
	}
	return out, nil
}

func newNovelBookDepthCmd(flags *rootFlags) *cobra.Command {
	var flagBands string
	var flagCount int

	cmd := &cobra.Command{
		Use:   "depth <pair>",
		Short: "See spread, mid, and how much liquidity sits within 0.1%, 0.5%, and 1% of mid on each side, plus bid/ask imbalance.",
		Long: "Use this command to measure liquidity near the mid (spread, depth within N% bands, imbalance).\n" +
			"Do NOT use this command to estimate the fill price of a specific order size; use 'book impact' instead.",
		Example:     "  kraken-pp-cli book depth BTC/USD --bands 0.1,0.5,1 --agent",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "pair=BTC/USD"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				if dryRunOK(flags) || requiredInputWaived() {
					return writeDryRun(cmd.OutOrStdout(), flags, "book depth")
				}
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pair is required, e.g. kraken-pp-cli book depth BTC/USD"))
			}
			bands, err := parseBands(flagBands)
			if err != nil {
				return usageErr(err)
			}
			if flagCount < 1 || flagCount > 500 {
				return usageErr(fmt.Errorf("--count must be between 1 and 500"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "book depth "+normalizePairArg(args[0]))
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
			return emitJSON(cmd, flags, computeDepth(book, bands))
		},
	}
	cmd.Flags().StringVar(&flagBands, "bands", "0.1,0.5,1", "Comma-separated percent distances from mid to sum liquidity within")
	cmd.Flags().IntVar(&flagCount, "count", 500, "Order book levels per side to fetch (1-500)")
	return cmd
}
