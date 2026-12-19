// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored novel command: order book depth bands and slippage estimate.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type bookLevel struct {
	Price float64
	Size  float64
}

type depthBand struct {
	Pct       float64 `json:"pct"`
	BidBase   float64 `json:"bid_base"`
	BidQuote  float64 `json:"bid_quote"`
	AskBase   float64 `json:"ask_base"`
	AskQuote  float64 `json:"ask_quote"`
	Imbalance float64 `json:"imbalance"`
}

type slippageEstimate struct {
	Side        string  `json:"side"`
	Notional    float64 `json:"notional"`
	FilledQuote float64 `json:"filled_quote"`
	FilledBase  float64 `json:"filled_base"`
	AvgPrice    float64 `json:"avg_price"`
	SlippageBps float64 `json:"slippage_bps"`
	LevelsUsed  int     `json:"levels_used"`
	FullyFilled bool    `json:"fully_filled"`
}

type depthView struct {
	ProductID string             `json:"product_id"`
	BestBid   float64            `json:"best_bid"`
	BestAsk   float64            `json:"best_ask"`
	Mid       float64            `json:"mid"`
	SpreadBps float64            `json:"spread_bps"`
	Bands     []depthBand        `json:"bands"`
	Slippage  []slippageEstimate `json:"slippage,omitempty"`
	BidLevels int                `json:"bid_levels"`
	AskLevels int                `json:"ask_levels"`
	Sequence  int64              `json:"sequence"`
	Time      string             `json:"time"`
}

// parseBookSide reads [[price, size, num_orders], ...] levels.
func parseBookSide(raw []json.RawMessage) []bookLevel {
	out := make([]bookLevel, 0, len(raw))
	for _, r := range raw {
		var cells []any
		if json.Unmarshal(r, &cells) != nil || len(cells) < 2 {
			continue
		}
		p, s := cellFloat(cells[0]), cellFloat(cells[1])
		if p <= 0 || s <= 0 {
			continue
		}
		out = append(out, bookLevel{Price: p, Size: s})
	}
	return out
}

func cellFloat(v any) float64 {
	switch t := v.(type) {
	case string:
		return num(t)
	case float64:
		return t
	}
	return 0
}

// computeBands sums depth within each percentage of mid.
func computeBands(bids, asks []bookLevel, mid float64, pcts []float64) []depthBand {
	out := make([]depthBand, 0, len(pcts))
	for _, pct := range pcts {
		b := depthBand{Pct: pct}
		lo, hi := mid*(1-pct/100), mid*(1+pct/100)
		for _, l := range bids {
			if l.Price >= lo {
				b.BidBase += l.Size
				b.BidQuote += l.Size * l.Price
			}
		}
		for _, l := range asks {
			if l.Price <= hi {
				b.AskBase += l.Size
				b.AskQuote += l.Size * l.Price
			}
		}
		if total := b.BidQuote + b.AskQuote; total > 0 {
			b.Imbalance = round((b.BidQuote-b.AskQuote)/total, 4)
		}
		b.BidBase, b.AskBase = round(b.BidBase, 8), round(b.AskBase, 8)
		b.BidQuote, b.AskQuote = round(b.BidQuote, 2), round(b.AskQuote, 2)
		out = append(out, b)
	}
	return out
}

// walkBook fills a market order of notional quote currency against levels
// (asks for a buy, bids for a sell) and reports average price and slippage.
func walkBook(levels []bookLevel, notional, mid float64, side string) slippageEstimate {
	est := slippageEstimate{Side: side, Notional: notional}
	remaining := notional
	for _, l := range levels {
		if remaining <= 0 {
			break
		}
		levelQuote := l.Price * l.Size
		take := levelQuote
		if take > remaining {
			take = remaining
		}
		est.FilledQuote += take
		est.FilledBase += take / l.Price
		remaining -= take
		est.LevelsUsed++
	}
	est.FullyFilled = remaining <= 1e-9
	if est.FilledBase > 0 {
		est.AvgPrice = est.FilledQuote / est.FilledBase
		if mid > 0 {
			if side == "buy" {
				est.SlippageBps = (est.AvgPrice - mid) / mid * 10000
			} else {
				est.SlippageBps = (mid - est.AvgPrice) / mid * 10000
			}
		}
	}
	est.FilledQuote = round(est.FilledQuote, 2)
	est.FilledBase = round(est.FilledBase, 8)
	est.AvgPrice = round(est.AvgPrice, 8)
	est.SlippageBps = round(est.SlippageBps, 3)
	return est
}

func parsePctList(s string) ([]float64, error) {
	out := make([]float64, 0)
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		f, err := strconv.ParseFloat(part, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 || f > 100 {
			return nil, fmt.Errorf("invalid --pct value %q (use numbers like 0.1,0.5,1)", part)
		}
		out = append(out, f)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("--pct needs at least one percentage")
	}
	sort.Float64s(out)
	return out, nil
}

func newNovelDepthCmd(flags *rootFlags) *cobra.Command {
	var flagPct string
	var flagNotional float64

	cmd := &cobra.Command{
		Use:   "depth [product_id]",
		Short: "Spread, depth within % of mid, book imbalance and slippage for a market order",
		Long: `Read the level-2 order book for one pair and report mid, spread in basis
points, cumulative bid/ask size and notional within each percentage band of mid,
the bid/ask imbalance, and (with --notional) the average fill price and slippage
of a hypothetical market buy and sell of that quote-currency amount. No order is
placed.

Use this command for depth, imbalance and slippage numbers.
Do NOT use this command to dump raw book levels; use 'products book' instead.`,
		Example: strings.Trim(`
  coinbase-exchange-pp-cli depth BTC-USD --pct 0.1,0.5,1 --notional 50000 --agent
  coinbase-exchange-pp-cli depth ETH-USD`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "product_id=BTC-USD"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "depth")
			}
			if len(args) != 1 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("exactly one product_id is required, for example BTC-USD"))
			}
			pcts, err := parsePctList(flagPct)
			if err != nil {
				return usageErr(err)
			}
			if math.IsNaN(flagNotional) || math.IsInf(flagNotional, 0) || flagNotional < 0 {
				return usageErr(fmt.Errorf("--notional must be a finite number >= 0"))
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
			data, err := c.Get(ctx, productPath(id, "book"), map[string]string{"level": "2"})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var book struct {
				Bids     []json.RawMessage `json:"bids"`
				Asks     []json.RawMessage `json:"asks"`
				Sequence int64             `json:"sequence"`
				Time     string            `json:"time"`
			}
			if err := json.Unmarshal(data, &book); err != nil {
				return apiErr(fmt.Errorf("parsing order book: %w", err))
			}
			bids, asks := parseBookSide(book.Bids), parseBookSide(book.Asks)
			sort.Slice(bids, func(i, j int) bool { return bids[i].Price > bids[j].Price })
			sort.Slice(asks, func(i, j int) bool { return asks[i].Price < asks[j].Price })
			if len(bids) == 0 || len(asks) == 0 {
				return apiErr(fmt.Errorf("order book for %s is empty on one side (bids=%d asks=%d)", id, len(bids), len(asks)))
			}
			view := depthView{
				ProductID: id,
				BestBid:   bids[0].Price,
				BestAsk:   asks[0].Price,
				// Round to 9 places: the midpoint of two 8-decimal prices needs at most 9,
				// and this strips float artifacts such as 42186.899999999994.
				Mid:       round((bids[0].Price+asks[0].Price)/2, 9),
				BidLevels: len(bids),
				AskLevels: len(asks),
				Sequence:  book.Sequence,
				Time:      book.Time,
			}
			view.SpreadBps = round(spreadBps(view.BestBid, view.BestAsk), 3)
			view.Bands = computeBands(bids, asks, view.Mid, pcts)
			if flagNotional > 0 {
				view.Slippage = []slippageEstimate{
					walkBook(asks, flagNotional, view.Mid, "buy"),
					walkBook(bids, flagNotional, view.Mid, "sell"),
				}
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  bid %g  ask %g  mid %g  spread %.3f bps\n\n", sanitizeText(id), view.BestBid, view.BestAsk, view.Mid, view.SpreadBps)
			if err := printAutoTable(cmd.OutOrStdout(), toRowMaps(view.Bands)); err != nil {
				return err
			}
			if len(view.Slippage) > 0 {
				fmt.Fprintln(cmd.OutOrStdout())
				return printAutoTable(cmd.OutOrStdout(), toRowMaps(view.Slippage))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagPct, "pct", "0.1,0.5,1,2", "Comma-separated percentage bands around mid to sum depth within")
	cmd.Flags().Float64Var(&flagNotional, "notional", 0, "Quote-currency size of a hypothetical market order to estimate slippage for (0 skips)")
	return cmd
}
