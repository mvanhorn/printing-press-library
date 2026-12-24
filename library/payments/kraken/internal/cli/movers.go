// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

// fiatLikeQuotes are quote currencies where a 10000 volume floor is meaningful.
var fiatLikeQuotes = map[string]bool{"USD": true, "EUR": true, "GBP": true, "CAD": true, "AUD": true, "JPY": true, "CHF": true, "USDT": true, "USDC": true, "DAI": true, "PYUSD": true, "RLUSD": true}

type assetPairInfo struct {
	Altname string `json:"altname"`
	Wsname  string `json:"wsname"`
	Base    string `json:"base"`
	Quote   string `json:"quote"`
	Status  string `json:"status"`
}

type moverRow struct {
	Pair        string  `json:"pair"`
	Key         string  `json:"key"`
	Last        float64 `json:"last"`
	Open        float64 `json:"open"`
	ChangePct   float64 `json:"change_pct"`
	Bid         float64 `json:"bid"`
	Ask         float64 `json:"ask"`
	SpreadBps   float64 `json:"spread_bps"`
	Volume24h   float64 `json:"volume_24h"`
	QuoteVolume float64 `json:"quote_volume"`
	Trades24h   float64 `json:"trades_24h"`
}

type tickerEntry struct {
	A []any `json:"a"`
	B []any `json:"b"`
	C []any `json:"c"`
	V []any `json:"v"`
	P []any `json:"p"`
	T []any `json:"t"`
	O any   `json:"o"`
}

func at(xs []any, i int) any {
	if i < len(xs) {
		return xs[i]
	}
	return nil
}

// pairMatches compares user input (BTC/USD, XBTUSD, btc-usd) against a pair's names.
func pairMatches(input, key string, p assetPairInfo) bool {
	in := strings.ReplaceAll(normalizePairArg(input), "/", "")
	alt := strings.ReplaceAll(strings.ToUpper(p.Wsname), "/", "")
	cands := []string{strings.ToUpper(key), strings.ToUpper(p.Altname), alt}
	if strings.HasPrefix(in, "BTC") {
		cands = append(cands, "BTC"+strings.TrimPrefix(alt, "XBT"))
	}
	for _, c := range cands {
		if c == in {
			return true
		}
	}
	return false
}

func buildMovers(tickers map[string]tickerEntry, pairs map[string]assetPairInfo, quote string, watch []string) []moverRow {
	quote = strings.ToUpper(quote)
	rows := []moverRow{}
	for key, t := range tickers {
		p, ok := pairs[key]
		if !ok {
			continue
		}
		if len(watch) > 0 {
			hit := false
			for _, w := range watch {
				if pairMatches(w, key, p) {
					hit = true
					break
				}
			}
			if !hit {
				continue
			}
		} else if quote != "" && !strings.HasSuffix(strings.ToUpper(p.Wsname), "/"+quote) {
			continue
		}
		r := moverRow{Pair: p.Wsname, Key: key, Last: num(at(t.C, 0)), Open: num(t.O), Bid: num(at(t.B, 0)), Ask: num(at(t.A, 0)),
			Volume24h: num(at(t.V, 1)), Trades24h: num(at(t.T, 1))}
		if r.Pair == "" {
			r.Pair = key
		}
		if r.Open > 0 {
			r.ChangePct = round((r.Last-r.Open)/r.Open*100, 3)
		}
		if mid := (r.Bid + r.Ask) / 2; mid > 0 && r.Ask >= r.Bid {
			r.SpreadBps = round((r.Ask-r.Bid)/mid*1e4, 3)
		}
		r.QuoteVolume = round(r.Volume24h*num(at(t.P, 1)), 8)
		rows = append(rows, r)
	}
	return rows
}

func sortMovers(rows []moverRow, by string) {
	sort.SliceStable(rows, func(i, j int) bool {
		switch by {
		case "volume":
			return rows[i].QuoteVolume > rows[j].QuoteVolume
		case "spread":
			return rows[i].SpreadBps > rows[j].SpreadBps
		case "losers":
			return rows[i].ChangePct < rows[j].ChangePct
		default:
			return math.Abs(rows[i].ChangePct) > math.Abs(rows[j].ChangePct)
		}
	})
}

func newNovelMoversCmd(flags *rootFlags) *cobra.Command {
	var flagQuote, flagBy, flagPairs string
	var flagTop int
	var flagMinVolume float64

	cmd := &cobra.Command{
		Use:   "movers",
		Short: "Rank pairs by 24h change, quote volume, or spread, filtered to a quote currency or your watchlist.",
		Long: "Use this command to rank pairs by 24h change, quote volume, or spread, or to get a computed summary row for a watchlist.\n" +
			"Do NOT use this command for the raw Kraken ticker payload of specific pairs; use 'public get-ticker-information' instead.\n\n" +
			"24h change is computed from today's open (midnight UTC) to the last trade, as Kraken defines 'o'.",
		Example:     "  kraken-pp-cli movers --quote USD --top 10 --by change --agent",
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			by := strings.ToLower(flagBy)
			switch by {
			case "change", "volume", "spread", "losers":
			default:
				return usageErr(fmt.Errorf("--by must be one of change, volume, spread, losers"))
			}
			if flagTop < 1 {
				return usageErr(fmt.Errorf("--top must be at least 1"))
			}
			if math.IsNaN(flagMinVolume) || math.IsInf(flagMinVolume, 0) || flagMinVolume < 0 {
				return usageErr(fmt.Errorf("--min-volume must be 0 or a positive finite number"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "movers")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			pairData, err := krakenGet(cmd.Context(), c, "/public/AssetPairs", nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var pairs map[string]assetPairInfo
			if err := json.Unmarshal(pairData, &pairs); err != nil {
				return shapeErr(cmd, flags, []moverRow{}, fmt.Errorf("unexpected AssetPairs response: %w", err))
			}
			tickData, err := krakenGet(cmd.Context(), c, "/public/Ticker", nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var tickers map[string]tickerEntry
			if err := json.Unmarshal(tickData, &tickers); err != nil {
				return shapeErr(cmd, flags, []moverRow{}, fmt.Errorf("unexpected Ticker response: %w", err))
			}
			var watch []string
			for _, p := range strings.Split(flagPairs, ",") {
				if strings.TrimSpace(p) != "" {
					watch = append(watch, strings.TrimSpace(p))
				}
			}
			rows := buildMovers(tickers, pairs, flagQuote, watch)
			minVol := flagMinVolume
			if !cmd.Flags().Changed("min-volume") && (len(watch) > 0 || !fiatLikeQuotes[strings.ToUpper(flagQuote)]) {
				// The 10000 default is a fiat/stablecoin amount; it would hide
				// everything quoted in XBT/ETH and pairs the user listed explicitly.
				minVol = 0
			}
			filtered := make([]moverRow, 0, len(rows))
			hidden := 0
			for _, r := range rows {
				if r.QuoteVolume >= minVol {
					filtered = append(filtered, r)
				} else {
					hidden++
				}
			}
			if hidden > 0 && len(filtered) == 0 {
				fmt.Fprintf(os.Stderr, "hint: %d pairs had 24h quote volume below --min-volume %g; pass --min-volume 0 to include them\n", hidden, minVol)
			}
			sortMovers(filtered, by)
			if len(filtered) > flagTop {
				filtered = filtered[:flagTop]
			}
			return emitJSON(cmd, flags, filtered)
		},
	}
	cmd.Flags().StringVar(&flagQuote, "quote", "USD", "Quote currency to rank within (e.g. USD, EUR, USDT); ignored when --pairs is set")
	cmd.Flags().StringVar(&flagBy, "by", "change", "Ranking: change (absolute % move), losers, volume (quote volume), spread (bps)")
	cmd.Flags().StringVar(&flagPairs, "pairs", "", "Comma-separated watchlist (e.g. BTC/USD,ETH/USD) instead of a whole quote market")
	cmd.Flags().IntVar(&flagTop, "top", 10, "Number of rows to return")
	cmd.Flags().Float64Var(&flagMinVolume, "min-volume", 10000, "Skip pairs with 24h quote volume below this amount (default 10000 for fiat/stablecoin quotes; not applied to --pairs or crypto quotes unless set)")
	return cmd
}
