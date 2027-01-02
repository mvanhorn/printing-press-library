// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/payments/kraken/internal/cliutil"
)

type tapeTrade struct {
	Price  float64 `json:"price"`
	Volume float64 `json:"volume"`
	Time   float64 `json:"time"`
	At     string  `json:"time_utc,omitempty"`
	Side   string  `json:"side"`
	Type   string  `json:"type"`
	ID     int64   `json:"trade_id,omitempty"`
}

type tapeReport struct {
	Pair          string      `json:"pair"`
	Window        string      `json:"window"`
	From          string      `json:"from"`
	To            string      `json:"to"`
	Trades        int         `json:"trades"`
	BuyVolume     float64     `json:"buy_volume"`
	SellVolume    float64     `json:"sell_volume"`
	BuyPct        float64     `json:"buy_pct"`
	NetTakerFlow  float64     `json:"net_taker_flow"`
	MarketVolume  float64     `json:"market_volume"`
	LimitVolume   float64     `json:"limit_volume"`
	VWAP          float64     `json:"vwap"`
	High          float64     `json:"high"`
	Low           float64     `json:"low"`
	Pages         int         `json:"pages"`
	Partial       bool        `json:"partial"`
	CoveragePct   float64     `json:"coverage_pct"`
	GapFrom       string      `json:"gap_from,omitempty"`
	GapTo         string      `json:"gap_to,omitempty"`
	LargestPrints []tapeTrade `json:"largest_prints"`
}

// parseTrades reads Kraken's positional rows: [price, volume, time, side, type, misc, trade_id].
func parseTrades(raw json.RawMessage) ([]tapeTrade, error) {
	var rows [][]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("unexpected trades shape: %w", err)
	}
	out := make([]tapeTrade, 0, len(rows))
	for _, r := range rows {
		if len(r) < 5 {
			continue
		}
		t := tapeTrade{Price: num(r[0]), Volume: num(r[1]), Time: num(r[2])}
		if s, ok := r[3].(string); ok {
			t.Side = map[string]string{"b": "buy", "s": "sell"}[s]
		}
		if s, ok := r[4].(string); ok {
			t.Type = map[string]string{"m": "market", "l": "limit"}[s]
		}
		if len(r) >= 7 {
			t.ID = int64(num(r[6]))
		}
		out = append(out, t)
	}
	return out, nil
}

func summarizeTape(pair string, window time.Duration, from time.Time, trades []tapeTrade, top int) tapeReport {
	r := tapeReport{Pair: pair, Window: window.String(), From: from.UTC().Format(time.RFC3339), To: time.Now().UTC().Format(time.RFC3339), Trades: len(trades)}
	var notional float64
	for i, t := range trades {
		if t.Side == "buy" {
			r.BuyVolume += t.Volume
		} else {
			r.SellVolume += t.Volume
		}
		if t.Type == "market" {
			r.MarketVolume += t.Volume
		} else {
			r.LimitVolume += t.Volume
		}
		notional += t.Price * t.Volume
		if i == 0 || t.Price > r.High {
			r.High = t.Price
		}
		if i == 0 || t.Price < r.Low {
			r.Low = t.Price
		}
	}
	total := r.BuyVolume + r.SellVolume
	if total > 0 {
		r.VWAP = round(notional/total, 8)
		r.BuyPct = round(r.BuyVolume/total*100, 2)
	}
	r.NetTakerFlow = round(r.BuyVolume-r.SellVolume, 8)
	r.BuyVolume, r.SellVolume = round(r.BuyVolume, 8), round(r.SellVolume, 8)
	r.MarketVolume, r.LimitVolume = round(r.MarketVolume, 8), round(r.LimitVolume, 8)
	sorted := make([]tapeTrade, 0, len(trades))
	sorted = append(sorted, trades...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Volume > sorted[j].Volume })
	if len(sorted) > top {
		sorted = sorted[:top]
	}
	for i := range sorted {
		sorted[i].At = epochUTC(sorted[i].Time)
	}
	r.LargestPrints = sorted
	return r
}

// tapePageWait pauses between trade pages to stay under Kraken's ~1 req/s
// public limit, or returns early when ctx ends. A variable so a test can tell
// when the wait starts.
var tapePageWait = func(ctx context.Context) error {
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func newNovelTapeCmd(flags *rootFlags) *cobra.Command {
	var flagWindow string
	var flagMaxPages, flagTop int

	cmd := &cobra.Command{
		Use:   "tape <pair>",
		Short: "Summarize recent trades over a window: buy vs sell volume, market vs limit, VWAP, and the largest prints.",
		Long: "Use this command for a live summary of recent executed trades (buy/sell split, VWAP, large prints) over a short window.\n" +
			"Do NOT use this command for candles or history older than the live window; use 'candles' instead.",
		Example:     "  kraken-pp-cli tape BTC/USD --window 15m --agent",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "pair=BTC/USD;--window=2m;--max-pages=2"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if len(args) == 0 {
				if dryRunOK(flags) || requiredInputWaived() {
					return writeDryRun(cmd.OutOrStdout(), flags, "tape")
				}
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("pair is required, e.g. kraken-pp-cli tape BTC/USD --window 1h"))
			}
			window, err := parseWindow(flagWindow)
			if err != nil {
				return usageErr(err)
			}
			if flagTop < 0 {
				return usageErr(fmt.Errorf("--top must be 0 or more"))
			}
			if flagMaxPages < 1 || flagMaxPages > 50 {
				return usageErr(fmt.Errorf("--max-pages must be between 1 and 50"))
			}
			pair := normalizePairArg(args[0])
			if (cliutil.IsDogfoodEnv() || cliutil.IsVerifyEnv()) && flagMaxPages > 2 {
				flagMaxPages = 2 // fit the live dogfood per-command timeout
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "tape "+pair)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			from := time.Now().Add(-window)
			cutoff := float64(from.UnixNano()) / 1e9
			empty := tapeReport{Pair: pair, Window: window.String(), LargestPrints: []tapeTrade{}}
			fetch := func(since string) (string, []tapeTrade, string, error) {
				params := map[string]string{"pair": pair, "count": "1000"}
				if since != "" {
					params["since"] = since
				}
				data, err := krakenGet(cmd.Context(), c, "/public/Trades", params)
				if err != nil {
					return "", nil, "", err
				}
				var m map[string]json.RawMessage
				if err := json.Unmarshal(data, &m); err != nil {
					return "", nil, "", errShape{err}
				}
				k, raw, err := firstPairKey(data)
				if err != nil {
					return "", nil, "", errShape{err}
				}
				batch, err := parseTrades(raw)
				if err != nil {
					return "", nil, "", errShape{err}
				}
				var next string
				_ = json.Unmarshal(m["last"], &next)
				return k, batch, next, nil
			}
			handle := func(err error) error {
				var se errShape
				if errors.As(err, &se) {
					return shapeErr(cmd, flags, empty, se.err)
				}
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			// 1. Newest page first so the most recent flow is always included.
			key, latest, _, err := fetch("")
			if err != nil {
				return handle(err)
			}
			pages := 1
			byID := map[string]tapeTrade{}
			add := func(ts []tapeTrade) {
				for _, t := range ts {
					if t.Time >= cutoff {
						byID[strconv.FormatInt(t.ID, 10)+"@"+strconv.FormatFloat(t.Time, 'f', 6, 64)] = t
					}
				}
			}
			add(latest)
			partial := false
			var gapFrom, gapTo float64
			if len(latest) >= 1000 && latest[0].Time > cutoff {
				// 2. The newest page does not reach back to the window start:
				// page forward from the window start until we meet it.
				newestStart := latest[0].Time
				since := strconv.FormatInt(from.UnixNano(), 10)
				reached := false
				var lastSeen float64 = cutoff
				for pages < flagMaxPages {
					if err := tapePageWait(cmd.Context()); err != nil {
						return err
					}
					_, batch, next, err := fetch(since)
					if err != nil {
						return handle(err)
					}
					pages++
					add(batch)
					if n := len(batch); n > 0 {
						lastSeen = batch[n-1].Time
					}
					if lastSeen >= newestStart || len(batch) < 1000 || next == "" || next <= since || len(next) != len(since) {
						reached = true
						break
					}
					since = next
				}
				if !reached {
					partial = true
					gapFrom, gapTo = lastSeen, newestStart
				}
			}
			all := make([]tapeTrade, 0, len(byID))
			for _, t := range byID {
				all = append(all, t)
			}
			sort.Slice(all, func(i, j int) bool { return all[i].Time < all[j].Time })
			r := summarizeTape(key, window, from, all, flagTop)
			r.Pages, r.Partial, r.CoveragePct = pages, partial, 100
			if partial {
				// Share of the window actually fetched; the summary stats describe only this part.
				if w := window.Seconds(); w > 0 {
					r.CoveragePct = round(max(0, w-(gapTo-gapFrom))/w*100, 1)
				}
				r.GapFrom, r.GapTo = epochUTC(gapFrom), epochUTC(gapTo)
				fmt.Fprintf(os.Stderr, "warning: trades between %s and %s were not fetched (page cap %d reached); summary covers %.1f%% of the window. Raise --max-pages or shorten --window\n", r.GapFrom, r.GapTo, flagMaxPages, r.CoveragePct)
			}
			return emitJSON(cmd, flags, r)
		},
	}
	cmd.Flags().StringVar(&flagWindow, "window", "15m", "How far back to summarize (e.g. 5m, 1h, 1d)")
	cmd.Flags().IntVar(&flagMaxPages, "max-pages", 5, "Maximum 1000-trade pages to fetch (1-50, paced at 1 req/s)")
	cmd.Flags().IntVar(&flagTop, "top", 5, "Number of largest prints to list")
	return cmd
}

func epochUTC(sec float64) string {
	return time.Unix(int64(sec), int64((sec-float64(int64(sec)))*1e9)).UTC().Format(time.RFC3339)
}
