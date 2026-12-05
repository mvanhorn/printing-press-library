// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type pulseRow struct {
	Symbol             string  `json:"symbol"`
	LastPrice          float64 `json:"last_price"`
	PriceChangePercent float64 `json:"price_change_percent"`
	QuoteVolume        float64 `json:"quote_volume"`
	High               float64 `json:"high_24h"`
	Low                float64 `json:"low_24h"`
	RangePosition      float64 `json:"range_position"`
	SpreadBps          float64 `json:"spread_bps"`
	BidQuote1Pct       float64 `json:"bid_quote_within_1pct"`
	AskQuote1Pct       float64 `json:"ask_quote_within_1pct"`
	Liquidity1PctLower bool    `json:"liquidity_is_lower_bound"`
	TickSize           string  `json:"tick_size,omitempty"`
	MinNotional        string  `json:"min_notional,omitempty"`
	Status             string  `json:"status,omitempty"`
	Error              string  `json:"error,omitempty"`
}

// rangePosition is where last sits in the 24h low..high range: 0 at the low, 1 at the high.
func rangePosition(last, low, high float64) float64 {
	if high <= low {
		return 0
	}
	p := (last - low) / (high - low)
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

func newNovelPulseCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pulse [symbol...]",
		Short: "One compact row per symbol with last price, 24h change, volume, range position, spread, and 1% liquidity.",
		Long: "Join the 24h ticker, a 500-level depth snapshot, and symbol rules into one compact row per symbol: last price, 24h change, quote volume, where price sits in the 24h range, spread in bps, quote liquidity within 1% of mid, tick size and min notional.\n\n" +
			"Use this command for a one-shot \"price, is it up, how liquid\" answer on named symbols. Do NOT use it for market-wide rankings (use 'movers') or a detailed depth/slippage breakdown (use 'book').\n\n" +
			"On very deep books (BTCUSDT) 500 levels do not reach 1% from mid; those rows set liquidity_is_lower_bound. Use 'book --bands 1' for the full figure. Costs about 22 request weight per call (24h ticker plus exchangeInfo) plus 25 per symbol for depth.",
		Example: strings.Trim(`
  binance-pp-cli pulse BTCUSDT
  binance-pp-cli pulse BTCUSDT ETHUSDT SOLUSDT --agent
  binance-pp-cli pulse btc/usdt --select symbol,last_price,price_change_percent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "symbol=BTCUSDT"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "pulse")
			}
			syms := normalizeSymbols(args)
			if len(syms) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one symbol is required, e.g. BTCUSDT"))
			}
			if len(syms) > 20 {
				return usageErr(fmt.Errorf("pulse accepts at most 20 symbols per call; use 'movers' for market-wide views"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			tickers, err := fetchTicker24(ctx, c, syms)
			if err != nil {
				return symbolsErr(ctx, c, cmd.OutOrStdout(), err, flags, syms)
			}
			rules, err := fetchRules(ctx, c, syms)
			if err != nil {
				return symbolsErr(ctx, c, cmd.OutOrStdout(), err, flags, syms)
			}
			byS := map[string]ticker24{}
			for _, t := range tickers {
				byS[t.Symbol] = t
			}
			rows := make([]pulseRow, 0, len(syms))
			failures := 0
			for _, s := range syms {
				t := byS[s]
				r := rules[s]
				row := pulseRow{Symbol: s, LastPrice: parseF(t.LastPrice), PriceChangePercent: parseF(t.PriceChangePercent), QuoteVolume: parseF(t.QuoteVolume), High: parseF(t.HighPrice), Low: parseF(t.LowPrice), TickSize: r.TickSize, MinNotional: r.MinNotional, Status: r.Status}
				row.RangePosition = round2(rangePosition(row.LastPrice, row.Low, row.High))
				b, err := fetchOrderBook(ctx, c, s, 500)
				if err != nil {
					row.Error = err.Error()
					failures++
				} else if mid, spread, ok := bookMid(b); ok {
					row.SpreadBps = spread / mid * 10000
					band := bandLiquidity(b, 1)
					row.BidQuote1Pct, row.AskQuote1Pct, row.Liquidity1PctLower = band.BidQuote, band.AskQuote, band.Truncated
				}
				rows = append(rows, row)
			}
			if failures == len(syms) {
				return apiErr(fmt.Errorf("depth fetch failed for every symbol"))
			}
			if failures > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: depth fetch failed for %d of %d symbols; spread and liquidity are empty for those rows\n", failures, len(syms))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			items := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				spread, bid, ask, note := fmt.Sprintf("%.2f", r.SpreadBps), fmt.Sprintf("%.0f", r.BidQuote1Pct), fmt.Sprintf("%.0f", r.AskQuote1Pct), ""
				switch {
				case r.Error != "":
					spread, bid, ask, note = "n/a", "n/a", "n/a", "depth error: "+r.Error
				case r.Liquidity1PctLower:
					bid, ask, note = ">="+bid, ">="+ask, "500-level book ends inside 1%; liquidity is a lower bound"
				}
				items = append(items, map[string]any{"symbol": r.Symbol, "last": r.LastPrice, "change_%": fmt.Sprintf("%.2f", r.PriceChangePercent), "quote_vol": fmt.Sprintf("%.0f", r.QuoteVolume), "range_pos": r.RangePosition, "spread_bps": spread, "bid_1%": bid, "ask_1%": ask, "note": note})
			}
			return printAutoTable(cmd.OutOrStdout(), items)
		},
	}
	return cmd
}
