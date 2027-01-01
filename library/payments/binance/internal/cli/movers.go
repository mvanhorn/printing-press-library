// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type moverRow struct {
	Rank               int     `json:"rank"`
	Symbol             string  `json:"symbol"`
	LastPrice          string  `json:"lastPrice"`
	PriceChangePercent float64 `json:"priceChangePercent"`
	QuoteVolume        float64 `json:"quoteVolume"`
	HighPrice          string  `json:"highPrice"`
	LowPrice           string  `json:"lowPrice"`
	Trades             int64   `json:"trades"`
}

func newNovelMoversCmd(flags *rootFlags) *cobra.Command {
	var quote, by string
	var minQuoteVolume float64
	var limit int
	var losers bool

	cmd := &cobra.Command{
		Use:   "movers",
		Short: "Top gainers, losers, or highest-volume pairs for a quote asset, skipping thin and halted markets.",
		Long: "Rank every Binance Spot pair from one 24h ticker call, filtered to a quote asset, a minimum 24h quote volume, and pairs that are currently TRADING.\n\n" +
			"Use this command for market-wide rankings (\"top gainers\", \"highest volume USDT pairs\"). Do NOT use this command for one named symbol's move today; use 'pulse' instead.\n\n" +
			"Costs about 100 request weight (all-symbol 24h ticker 80 + exchangeInfo 20) of the 6000 per minute budget.",
		Example: strings.Trim(`
  binance-pp-cli movers --quote USDT --by pct --min-quote-volume 1000000 --limit 10 --agent
  binance-pp-cli movers --quote USDT --losers --limit 5
  binance-pp-cli movers --quote BTC --by volume --limit 20 --csv`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "--quote=USDT;--limit=5"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "movers")
			}
			by = strings.ToLower(strings.TrimSpace(by))
			if by != "pct" && by != "volume" {
				return usageErr(fmt.Errorf("--by must be pct or volume, got %q", by))
			}
			if limit <= 0 {
				return usageErr(fmt.Errorf("--limit must be positive"))
			}
			quote = strings.ToUpper(strings.TrimSpace(quote))
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			tickers, err := fetchTicker24(ctx, c, nil)
			if err != nil {
				return marketErr(cmd.OutOrStdout(), err, flags)
			}
			rules, err := fetchRules(ctx, c, nil)
			if err != nil {
				return marketErr(cmd.OutOrStdout(), err, flags)
			}
			rows := make([]moverRow, 0, len(tickers))
			for _, t := range tickers {
				r, ok := rules[t.Symbol]
				if !ok || r.Status != "TRADING" {
					continue
				}
				if quote != "" && r.QuoteAsset != quote {
					continue
				}
				qv := parseF(t.QuoteVolume)
				if qv < minQuoteVolume {
					continue
				}
				rows = append(rows, moverRow{Symbol: t.Symbol, LastPrice: t.LastPrice, PriceChangePercent: parseF(t.PriceChangePercent), QuoteVolume: qv, HighPrice: t.HighPrice, LowPrice: t.LowPrice, Trades: t.Count})
			}
			sort.SliceStable(rows, func(i, j int) bool {
				if by == "volume" {
					return rows[i].QuoteVolume > rows[j].QuoteVolume
				}
				if losers {
					return rows[i].PriceChangePercent < rows[j].PriceChangePercent
				}
				return rows[i].PriceChangePercent > rows[j].PriceChangePercent
			})
			if len(rows) > limit {
				rows = rows[:limit]
			}
			for i := range rows {
				rows[i].Rank = i + 1
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			if len(rows) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "No TRADING pairs (quote %q) with 24h quote volume >= %.0f.\n", quote, minQuoteVolume)
				return nil
			}
			items := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				items = append(items, map[string]any{"rank": r.Rank, "symbol": r.Symbol, "last": r.LastPrice, "change_%": fmt.Sprintf("%.2f", r.PriceChangePercent), "quote_volume": fmt.Sprintf("%.0f", r.QuoteVolume)})
			}
			return printAutoTable(cmd.OutOrStdout(), items)
		},
	}
	cmd.Flags().StringVar(&quote, "quote", "USDT", "Quote asset to rank within, e.g. USDT, FDUSD, BTC (empty ranks every quote asset; --min-quote-volume then mixes units)")
	cmd.Flags().StringVar(&by, "by", "pct", "Ranking key: pct (24h percent change) or volume (24h quote volume)")
	cmd.Flags().BoolVar(&losers, "losers", false, "With --by pct, rank biggest decliners first instead of gainers")
	cmd.Flags().Float64Var(&minQuoteVolume, "min-quote-volume", 100000, "Skip pairs whose 24h quote-asset volume is below this (filters thin markets)")
	cmd.Flags().IntVar(&limit, "limit", 20, "Number of ranked pairs to return")
	return cmd
}
