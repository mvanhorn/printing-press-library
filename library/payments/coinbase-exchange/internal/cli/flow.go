// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored novel command: taker buy/sell pressure from recent trades.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/payments/coinbase-exchange/internal/cliutil"
)

type exchangeTrade struct {
	TradeID int64  `json:"trade_id"`
	Side    string `json:"side"`
	Size    string `json:"size"`
	Price   string `json:"price"`
	Time    string `json:"time"`
}

type flowPrint struct {
	TradeID   int64   `json:"trade_id"`
	TakerSide string  `json:"taker_side"`
	Price     float64 `json:"price"`
	Size      float64 `json:"size"`
	Notional  float64 `json:"notional"`
	Time      string  `json:"time"`
}

type flowView struct {
	ProductID      string      `json:"product_id"`
	Window         string      `json:"window"`
	From           string      `json:"from"`
	To             string      `json:"to"`
	Trades         int         `json:"trades"`
	TakerBuyBase   float64     `json:"taker_buy_base"`
	TakerSellBase  float64     `json:"taker_sell_base"`
	TakerBuyQuote  float64     `json:"taker_buy_quote"`
	TakerSellQuote float64     `json:"taker_sell_quote"`
	NetBase        float64     `json:"net_base"`
	BuyRatio       float64     `json:"buy_ratio"`
	VWAP           float64     `json:"vwap"`
	Largest        []flowPrint `json:"largest"`
	ScannedTrades  int         `json:"scanned_trades"`
	PagesFetched   int         `json:"pages_fetched"`
	WindowCovered  bool        `json:"window_covered"`
	CoveredSeconds int64       `json:"covered_seconds"`
	Note           string      `json:"note,omitempty"`
}

// takerSide converts the Exchange's maker-side label to the aggressor side:
// a trade whose maker order was a buy was hit by a taker sell.
func takerSide(makerSide string) string {
	switch strings.ToLower(makerSide) {
	case "buy":
		return "sell"
	case "sell":
		return "buy"
	}
	return "unknown"
}

// aggregateFlow summarizes trades at or after cutoff.
func aggregateFlow(trades []exchangeTrade, cutoff time.Time, top int) flowView {
	v := flowView{Largest: make([]flowPrint, 0)}
	var notionalSum, baseSum float64
	prints := make([]flowPrint, 0)
	var first, last time.Time
	for _, t := range trades {
		ts, err := time.Parse(time.RFC3339Nano, t.Time)
		if err != nil || ts.Before(cutoff) {
			continue
		}
		price, size := num(t.Price), num(t.Size)
		if price <= 0 || size <= 0 {
			continue
		}
		side := takerSide(t.Side)
		notional := price * size
		switch side {
		case "buy":
			v.TakerBuyBase += size
			v.TakerBuyQuote += notional
		case "sell":
			v.TakerSellBase += size
			v.TakerSellQuote += notional
		}
		notionalSum += notional
		baseSum += size
		v.Trades++
		if first.IsZero() || ts.Before(first) {
			first = ts
		}
		if ts.After(last) {
			last = ts
		}
		prints = append(prints, flowPrint{TradeID: t.TradeID, TakerSide: side, Price: price, Size: size, Notional: round(notional, 2), Time: t.Time})
	}
	if baseSum > 0 {
		v.VWAP = round(notionalSum/baseSum, 8)
	}
	if total := v.TakerBuyBase + v.TakerSellBase; total > 0 {
		v.BuyRatio = round(v.TakerBuyBase/total, 4)
	}
	v.NetBase = round(v.TakerBuyBase-v.TakerSellBase, 8)
	v.TakerBuyBase, v.TakerSellBase = round(v.TakerBuyBase, 8), round(v.TakerSellBase, 8)
	v.TakerBuyQuote, v.TakerSellQuote = round(v.TakerBuyQuote, 2), round(v.TakerSellQuote, 2)
	sort.SliceStable(prints, func(i, j int) bool { return prints[i].Notional > prints[j].Notional })
	if top <= 0 {
		prints = make([]flowPrint, 0)
	} else if len(prints) > top {
		prints = prints[:top]
	}
	v.Largest = prints
	if !first.IsZero() {
		v.From = first.UTC().Format(time.RFC3339)
		v.To = last.UTC().Format(time.RFC3339)
	}
	return v
}

func newNovelFlowCmd(flags *rootFlags) *cobra.Command {
	var flagWindow string
	var flagTop int
	var flagMaxPages int

	cmd := &cobra.Command{
		Use:   "flow [product_id]",
		Short: "Taker buy vs sell volume, net flow, VWAP and largest prints over a recent window",
		Long: `Page recent trades for one pair (1000 per request, following the trade-id
cursor) until the window is covered or --max-pages is reached, convert the
Exchange's maker side to the taker (aggressor) side, and report buy vs sell
volume, net flow, buy ratio, VWAP and the largest prints.

Use this command for aggregated buy/sell pressure over a time window.
Do NOT use this command to list raw trades; use 'products trades' instead.`,
		Example: strings.Trim(`
  coinbase-exchange-pp-cli flow BTC-USD --window 15m --top 5 --agent
  coinbase-exchange-pp-cli flow ETH-USD --window 1h --max-pages 10`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "product_id=BTC-USD;--window=5m"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "flow")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("exactly one product_id is required, for example BTC-USD"))
			}
			window, err := parseLookback(flagWindow)
			if err != nil {
				return usageErr(fmt.Errorf("--window: %w", err))
			}
			if flagTop < 0 {
				return usageErr(fmt.Errorf("--top must be >= 0"))
			}
			if flagMaxPages < 1 {
				return usageErr(fmt.Errorf("--max-pages must be >= 1"))
			}
			maxPages := flagMaxPages
			if cliutil.IsDogfoodEnv() && maxPages > 2 {
				maxPages = 2
			}
			id, err := validateProductID(args[0])
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			cutoff := time.Now().Add(-window)
			all := make([]exchangeTrade, 0)
			covered := false
			pages := 0
			after := ""
			seen := map[int64]bool{}
			stalled := false
			lastCursor := int64(0)
			for pages < maxPages {
				params := map[string]string{"limit": "1000"}
				if after != "" {
					params["after"] = after
				}
				data, err := c.GetNoCache(ctx, productPath(id, "trades"), params)
				if err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
				pages++
				var page []exchangeTrade
				if err := json.Unmarshal(data, &page); err != nil {
					return apiErr(fmt.Errorf("parsing trades page %d: %w", pages, err))
				}
				if len(page) == 0 {
					covered = true
					break
				}
				oldest := page[0]
				for _, t := range page {
					if t.TradeID < oldest.TradeID {
						oldest = t
					}
					if !seen[t.TradeID] {
						seen[t.TradeID] = true
						all = append(all, t)
					}
				}
				if lastCursor != 0 && oldest.TradeID >= lastCursor {
					stalled = true
					break
				}
				lastCursor = oldest.TradeID
				if ts, err := time.Parse(time.RFC3339Nano, oldest.Time); err == nil && ts.Before(cutoff) {
					covered = true
					break
				}
				after = strconv.FormatInt(oldest.TradeID, 10)
			}
			view := aggregateFlow(all, cutoff, flagTop)
			view.ProductID = id
			view.Window = flagWindow
			view.ScannedTrades = len(all)
			view.PagesFetched = pages
			view.WindowCovered = covered
			if from, err1 := time.Parse(time.RFC3339, view.From); err1 == nil {
				if to, err2 := time.Parse(time.RFC3339, view.To); err2 == nil {
					view.CoveredSeconds = int64(to.Sub(from).Seconds())
				}
			}
			if stalled {
				view.Note = fmt.Sprintf("trade pagination stopped advancing after %d pages; totals cover only %ds (%s to %s) of the %s window", pages, view.CoveredSeconds, view.From, view.To, sanitizeText(flagWindow))
				fmt.Fprintln(cmd.ErrOrStderr(), "warning: "+view.Note)
			} else if !covered {
				view.Note = fmt.Sprintf("stopped after %d pages before reaching the window start; totals cover only %ds (%s to %s) of the %s window; raise --max-pages to cover it", pages, view.CoveredSeconds, view.From, view.To, sanitizeText(flagWindow))
				fmt.Fprintln(cmd.ErrOrStderr(), "warning: "+view.Note)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s  window %s  trades %d  (%s to %s)\n", sanitizeText(id), sanitizeText(flagWindow), view.Trades, view.From, view.To)
			fmt.Fprintf(w, "taker buy  %.8g base  %.2f quote\n", view.TakerBuyBase, view.TakerBuyQuote)
			fmt.Fprintf(w, "taker sell %.8g base  %.2f quote\n", view.TakerSellBase, view.TakerSellQuote)
			fmt.Fprintf(w, "net %.8g base  buy ratio %.2f%%  VWAP %g\n", view.NetBase, view.BuyRatio*100, view.VWAP)
			if len(view.Largest) > 0 {
				fmt.Fprintln(w)
				return printAutoTable(w, toRowMaps(view.Largest))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagWindow, "window", "15m", "Lookback window, for example 5m, 1h or 1d")
	cmd.Flags().IntVar(&flagTop, "top", 5, "Number of largest prints (by notional) to list")
	cmd.Flags().IntVar(&flagMaxPages, "max-pages", 60, "Maximum 1000-trade pages to fetch before stopping (busy pairs trade thousands per minute)")
	return cmd
}
