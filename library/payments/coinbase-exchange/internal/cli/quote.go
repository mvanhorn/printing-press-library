// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored novel command: compact multi-pair quote.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type quoteRow struct {
	ProductID  string  `json:"product_id"`
	Last       float64 `json:"last"`
	Bid        float64 `json:"bid"`
	Ask        float64 `json:"ask"`
	SpreadBps  float64 `json:"spread_bps"`
	ChangePct  float64 `json:"change_pct"`
	High24h    float64 `json:"high_24h"`
	Low24h     float64 `json:"low_24h"`
	VolumeBase float64 `json:"volume_base"`
	Time       string  `json:"time"`
}

type fetchFailure struct {
	ProductID string `json:"product_id"`
	Error     string `json:"error"`
}

type quoteView struct {
	Quotes        []quoteRow     `json:"quotes"`
	FetchFailures []fetchFailure `json:"fetch_failures"`
}

type tickerResp struct {
	Ask    string `json:"ask"`
	Bid    string `json:"bid"`
	Price  string `json:"price"`
	Volume string `json:"volume"`
	Time   string `json:"time"`
}

// spreadBps returns the bid/ask spread relative to mid in basis points.
func spreadBps(bid, ask float64) float64 {
	if bid <= 0 || ask <= 0 {
		return 0
	}
	mid := (bid + ask) / 2
	return (ask - bid) / mid * 10000
}

func newNovelQuoteCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "quote [product_id...]",
		Short: "Last, bid, ask, spread and 24h change for one or more pairs in one table",
		Long: `Print last price, best bid/ask, spread in basis points, 24h change and volume
for one or more pairs. Uses one /products/stats call plus one ticker per pair,
paced by the client rate limiter.

Use this command for a compact quote on one or many pairs.
Do NOT use this command for the full raw ticker payload of one pair; use 'products ticker' instead.`,
		Example: strings.Trim(`
  coinbase-exchange-pp-cli quote BTC-USD ETH-USD SOL-USD --agent
  coinbase-exchange-pp-cli quote btc/usd`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "a=BTC-USD;b=ETH-USD"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "quote")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one product_id is required, for example BTC-USD"))
			}
			if len(args) > 25 {
				return usageErr(fmt.Errorf("at most 25 product IDs per call (got %d)", len(args)))
			}
			ids := make([]string, 0, len(args))
			for _, raw := range args {
				id, err := validateProductID(raw)
				if err != nil {
					return err
				}
				ids = append(ids, id)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			stats, err := fetchAllStats(ctx, flags)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			view := quoteView{Quotes: make([]quoteRow, 0, len(args)), FetchFailures: make([]fetchFailure, 0)}
			for _, id := range ids {
				data, err := c.Get(ctx, productPath(id, "ticker"), map[string]string{})
				if err != nil {
					view.FetchFailures = append(view.FetchFailures, fetchFailure{ProductID: id, Error: err.Error()})
					continue
				}
				var t tickerResp
				if err := json.Unmarshal(data, &t); err != nil {
					view.FetchFailures = append(view.FetchFailures, fetchFailure{ProductID: id, Error: "unparseable ticker: " + err.Error()})
					continue
				}
				s := stats[id]
				bid, ask, last := num(t.Bid), num(t.Ask), num(t.Price)
				view.Quotes = append(view.Quotes, quoteRow{
					ProductID:  id,
					Last:       last,
					Bid:        bid,
					Ask:        ask,
					SpreadBps:  round(spreadBps(bid, ask), 3),
					ChangePct:  round(changePct(num(s.Stats24h.Open), last), 3),
					High24h:    num(s.Stats24h.High),
					Low24h:     num(s.Stats24h.Low),
					VolumeBase: num(t.Volume),
					Time:       t.Time,
				})
			}
			if n := len(view.FetchFailures); n > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d tickers failed; see fetch_failures\n", n, len(args))
			}
			if len(view.Quotes) == 0 && len(view.FetchFailures) > 0 {
				if !wantsHumanTable(cmd.OutOrStdout(), flags) {
					_ = printJSONFiltered(cmd.OutOrStdout(), view, flags)
				}
				return notFoundErr(fmt.Errorf("no quotes returned: %s", view.FetchFailures[0].Error))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			if err := printAutoTable(cmd.OutOrStdout(), toRowMaps(view.Quotes)); err != nil {
				return err
			}
			for _, f := range view.FetchFailures {
				fmt.Fprintf(cmd.ErrOrStderr(), "%s: %s\n", sanitizeText(f.ProductID), sanitizeText(f.Error))
			}
			return nil
		},
	}
	return cmd
}
