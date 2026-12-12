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
	// Spread and liquidity are null when depth is unavailable (fetch failed
	// or the book is empty/one-sided), so a missing measurement never reads
	// as a real zero.
	SpreadBps          *float64 `json:"spread_bps"`
	BidQuote1Pct       *float64 `json:"bid_quote_within_1pct"`
	AskQuote1Pct       *float64 `json:"ask_quote_within_1pct"`
	Liquidity1PctLower bool     `json:"liquidity_is_lower_bound"`
	TickSize           string   `json:"tick_size,omitempty"`
	MinNotional        string   `json:"min_notional,omitempty"`
	Status             string   `json:"status,omitempty"`
	Error              string   `json:"error,omitempty"`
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

// buildPulseRow joins one symbol's ticker, rules, and depth snapshot. A depth
// fetch error or an empty/one-sided book leaves spread and liquidity null and
// sets Error, the same way book reports an unusable book.
func buildPulseRow(sym string, t ticker24, r symbolRules, b orderBook, depthErr error) pulseRow {
	row := pulseRow{Symbol: sym, LastPrice: parseF(t.LastPrice), PriceChangePercent: parseF(t.PriceChangePercent), QuoteVolume: parseF(t.QuoteVolume), High: parseF(t.HighPrice), Low: parseF(t.LowPrice), TickSize: r.TickSize, MinNotional: r.MinNotional, Status: r.Status}
	row.RangePosition = round2(rangePosition(row.LastPrice, row.Low, row.High))
	if depthErr != nil {
		row.Error = depthErr.Error()
		return row
	}
	mid, spread, ok := bookMid(b)
	if !ok {
		row.Error = "order book is empty or one-sided; spread and liquidity unavailable"
		return row
	}
	bps := spread / mid * 10000
	band := bandLiquidity(b, 1)
	bid, ask := band.BidQuote, band.AskQuote
	row.SpreadBps, row.BidQuote1Pct, row.AskQuote1Pct, row.Liquidity1PctLower = &bps, &bid, &ask, band.Truncated
	return row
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
			fetchFailures, unavailable := 0, 0
			for _, s := range syms {
				b, err := fetchOrderBook(ctx, c, s, 500)
				row := buildPulseRow(s, byS[s], rules[s], b, err)
				if err != nil {
					fetchFailures++
				}
				if row.Error != "" {
					unavailable++
				}
				rows = append(rows, row)
			}
			if fetchFailures == len(syms) {
				return apiErr(fmt.Errorf("depth fetch failed for every symbol"))
			}
			if unavailable > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: depth unavailable for %d of %d symbols; spread and liquidity are null for those rows (see error)\n", unavailable, len(syms))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				// Keep error under --agent compaction: it is sparse (only failed
				// rows carry it) and would otherwise be dropped by the 80% rule.
				return printJSONFilteredKeep(cmd.OutOrStdout(), rows, flags, "error")
			}
			items := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				spread, bid, ask, note := "n/a", "n/a", "n/a", ""
				if r.SpreadBps != nil && r.BidQuote1Pct != nil && r.AskQuote1Pct != nil {
					spread, bid, ask = fmt.Sprintf("%.2f", *r.SpreadBps), fmt.Sprintf("%.0f", *r.BidQuote1Pct), fmt.Sprintf("%.0f", *r.AskQuote1Pct)
				}
				switch {
				case r.Error != "":
					note = "depth unavailable: " + r.Error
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
