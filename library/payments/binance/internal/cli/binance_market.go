// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written shared helpers for the Binance market-data novel commands.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"sort"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/payments/binance/internal/client"
)

// symbolRules is the flattened view of one exchangeInfo symbol's filters.
type symbolRules struct {
	Symbol      string `json:"symbol"`
	Status      string `json:"status"`
	BaseAsset   string `json:"base_asset"`
	QuoteAsset  string `json:"quote_asset"`
	TickSize    string `json:"tick_size,omitempty"`
	MinPrice    string `json:"min_price,omitempty"`
	MaxPrice    string `json:"max_price,omitempty"`
	StepSize    string `json:"step_size,omitempty"`
	MinQty      string `json:"min_qty,omitempty"`
	MaxQty      string `json:"max_qty,omitempty"`
	MinNotional string `json:"min_notional,omitempty"`
	MaxNotional string `json:"max_notional,omitempty"`
}

type exchangeInfoSymbol struct {
	Symbol     string                   `json:"symbol"`
	Status     string                   `json:"status"`
	BaseAsset  string                   `json:"baseAsset"`
	QuoteAsset string                   `json:"quoteAsset"`
	Filters    []map[string]interface{} `json:"filters"`
}

func filterString(f map[string]interface{}, key string) string {
	if v, ok := f[key]; ok {
		switch t := v.(type) {
		case string:
			return t
		case float64:
			return strconv.FormatFloat(t, 'f', -1, 64)
		}
	}
	return ""
}

func flattenRules(s exchangeInfoSymbol) symbolRules {
	r := symbolRules{Symbol: s.Symbol, Status: s.Status, BaseAsset: s.BaseAsset, QuoteAsset: s.QuoteAsset}
	for _, f := range s.Filters {
		switch filterString(f, "filterType") {
		case "PRICE_FILTER":
			r.TickSize, r.MinPrice, r.MaxPrice = filterString(f, "tickSize"), filterString(f, "minPrice"), filterString(f, "maxPrice")
		case "LOT_SIZE":
			r.StepSize, r.MinQty, r.MaxQty = filterString(f, "stepSize"), filterString(f, "minQty"), filterString(f, "maxQty")
		case "NOTIONAL":
			r.MinNotional, r.MaxNotional = filterString(f, "minNotional"), filterString(f, "maxNotional")
		case "MIN_NOTIONAL":
			if r.MinNotional == "" {
				r.MinNotional = filterString(f, "minNotional")
			}
		}
	}
	return r
}

// normalizeSymbols upper-cases and de-duplicates symbol arguments, accepting
// "BTC/USDT", "btc-usdt" and comma-separated lists.
func normalizeSymbols(args []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(args))
	for _, a := range args {
		for _, part := range strings.Split(a, ",") {
			s := strings.ToUpper(strings.TrimSpace(part))
			s = strings.NewReplacer("/", "", "-", "", "_", "").Replace(s)
			if s == "" || seen[s] {
				continue
			}
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func symbolsParam(symbols []string) string {
	b, _ := json.Marshal(symbols)
	return string(b)
}

// fetchRules returns flattened rules keyed by symbol. With no symbols it
// fetches the full exchange (weight 20).
func fetchRules(ctx context.Context, c *client.Client, symbols []string) (map[string]symbolRules, error) {
	params := map[string]string{}
	if len(symbols) == 1 {
		params["symbol"] = symbols[0]
	} else if len(symbols) > 1 {
		params["symbols"] = symbolsParam(symbols)
	}
	data, err := c.Get(ctx, "/api/v3/exchangeInfo", params)
	if err != nil {
		return nil, err
	}
	var info struct {
		Symbols []exchangeInfoSymbol `json:"symbols"`
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, fmt.Errorf("parsing exchangeInfo: %w", err)
	}
	out := make(map[string]symbolRules, len(info.Symbols))
	for _, s := range info.Symbols {
		out[s.Symbol] = flattenRules(s)
	}
	return out, nil
}

type ticker24 struct {
	Symbol             string `json:"symbol"`
	LastPrice          string `json:"lastPrice"`
	PriceChange        string `json:"priceChange"`
	PriceChangePercent string `json:"priceChangePercent"`
	HighPrice          string `json:"highPrice"`
	LowPrice           string `json:"lowPrice"`
	Volume             string `json:"volume"`
	QuoteVolume        string `json:"quoteVolume"`
	Count              int64  `json:"count"`
}

func fetchTicker24(ctx context.Context, c *client.Client, symbols []string) ([]ticker24, error) {
	params := map[string]string{}
	if len(symbols) == 1 {
		params["symbol"] = symbols[0]
	} else if len(symbols) > 1 {
		params["symbols"] = symbolsParam(symbols)
	}
	data, err := c.GetNoCache(ctx, "/api/v3/ticker/24hr", params)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(string(data))
	if strings.HasPrefix(trimmed, "{") {
		var one ticker24
		if err := json.Unmarshal(data, &one); err != nil {
			return nil, fmt.Errorf("parsing ticker: %w", err)
		}
		return []ticker24{one}, nil
	}
	var many []ticker24
	if err := json.Unmarshal(data, &many); err != nil {
		return nil, fmt.Errorf("parsing ticker: %w", err)
	}
	return many, nil
}

type bookLevel struct {
	Price float64
	Qty   float64
}

type orderBook struct {
	Limit        int // levels requested per side; 0 when unknown
	LastUpdateID int64
	Bids         []bookLevel
	Asks         []bookLevel
}

func parseLevels(raw [][]string) ([]bookLevel, error) {
	out := make([]bookLevel, 0, len(raw))
	for _, lv := range raw {
		if len(lv) < 2 {
			continue
		}
		p, err := strconv.ParseFloat(lv[0], 64)
		if err != nil {
			return nil, fmt.Errorf("bad price %q: %w", lv[0], err)
		}
		q, err := strconv.ParseFloat(lv[1], 64)
		if err != nil {
			return nil, fmt.Errorf("bad qty %q: %w", lv[1], err)
		}
		out = append(out, bookLevel{p, q})
	}
	return out, nil
}

func parseOrderBook(data []byte) (orderBook, error) {
	var raw struct {
		LastUpdateID int64      `json:"lastUpdateId"`
		Bids         [][]string `json:"bids"`
		Asks         [][]string `json:"asks"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return orderBook{}, fmt.Errorf("parsing depth: %w", err)
	}
	bids, err := parseLevels(raw.Bids)
	if err != nil {
		return orderBook{}, err
	}
	asks, err := parseLevels(raw.Asks)
	if err != nil {
		return orderBook{}, err
	}
	sort.Slice(bids, func(i, j int) bool { return bids[i].Price > bids[j].Price })
	sort.Slice(asks, func(i, j int) bool { return asks[i].Price < asks[j].Price })
	return orderBook{LastUpdateID: raw.LastUpdateID, Bids: bids, Asks: asks}, nil
}

func fetchOrderBook(ctx context.Context, c *client.Client, symbol string, limit int) (orderBook, error) {
	data, err := c.GetNoCache(ctx, "/api/v3/depth", map[string]string{"symbol": symbol, "limit": strconv.Itoa(limit)})
	if err != nil {
		return orderBook{}, err
	}
	b, err := parseOrderBook(data)
	b.Limit = limit
	return b, err
}

// bookBand is quote-currency liquidity within pct percent of mid.
type bookBand struct {
	Pct       float64 `json:"pct"`
	BidQuote  float64 `json:"bid_quote"`
	AskQuote  float64 `json:"ask_quote"`
	Imbalance float64 `json:"imbalance"`
	Truncated bool    `json:"truncated,omitempty"`
}

func bookMid(b orderBook) (mid, spread float64, ok bool) {
	if len(b.Bids) == 0 || len(b.Asks) == 0 {
		return 0, 0, false
	}
	bb, ba := b.Bids[0].Price, b.Asks[0].Price
	return (bb + ba) / 2, ba - bb, true
}

func bandLiquidity(b orderBook, pct float64) bookBand {
	mid, _, ok := bookMid(b)
	band := bookBand{Pct: pct}
	if !ok {
		return band
	}
	lo, hi := mid*(1-pct/100), mid*(1+pct/100)
	for _, l := range b.Bids {
		if l.Price < lo {
			break
		}
		band.BidQuote += l.Price * l.Qty
	}
	for _, l := range b.Asks {
		if l.Price > hi {
			break
		}
		band.AskQuote += l.Price * l.Qty
	}
	// The fetched ladder may not reach the band edge; flag it so callers know
	// the figure is a lower bound.
	if (b.Limit == 0 || len(b.Bids) >= b.Limit) && b.Bids[len(b.Bids)-1].Price >= lo {
		band.Truncated = true
	}
	if (b.Limit == 0 || len(b.Asks) >= b.Limit) && b.Asks[len(b.Asks)-1].Price <= hi {
		band.Truncated = true
	}
	if tot := band.BidQuote + band.AskQuote; tot > 0 {
		band.Imbalance = (band.BidQuote - band.AskQuote) / tot
	}
	return band
}

// fillEstimate walks one side of the book to fill a quote-currency notional.
type fillEstimate struct {
	Side        string  `json:"side"`
	Notional    float64 `json:"notional"`
	FilledQuote float64 `json:"filled_quote"`
	FilledBase  float64 `json:"filled_base"`
	AvgPrice    float64 `json:"avg_price"`
	WorstPrice  float64 `json:"worst_price"`
	SlippageBps float64 `json:"slippage_bps"`
	FullyFilled bool    `json:"fully_filled"`
}

func estimateFill(b orderBook, side string, notional float64) fillEstimate {
	est := fillEstimate{Side: side, Notional: notional}
	mid, _, ok := bookMid(b)
	if !ok || notional <= 0 {
		return est
	}
	levels := b.Asks
	if side == "sell" {
		levels = b.Bids
	}
	remaining := notional
	for _, l := range levels {
		if remaining <= 0 {
			break
		}
		lvQuote := l.Price * l.Qty
		take := lvQuote
		if take > remaining {
			take = remaining
		}
		est.FilledQuote += take
		est.FilledBase += take / l.Price
		est.WorstPrice = l.Price
		remaining -= take
	}
	est.FullyFilled = remaining <= notional*1e-9
	if est.FilledBase > 0 {
		est.AvgPrice = est.FilledQuote / est.FilledBase
		diff := est.AvgPrice - mid
		if side == "sell" {
			diff = mid - est.AvgPrice
		}
		est.SlippageBps = diff / mid * 10000
	}
	return est
}

// marketErr maps Binance's invalid-symbol rejection (-1121) to the not-found
// exit code and routes everything else through the generated classifier.
func marketErr(w io.Writer, err error, flags *rootFlags) error {
	if err != nil && strings.Contains(err.Error(), `"code":-1121`) {
		return notFoundErr(fmt.Errorf("invalid symbol (Binance -1121); use the upper-case pair name, e.g. BTCUSDT: %w", err))
	}
	return classifyAPIError(w, err, flags)
}

// symbolsErr is marketErr for multi-symbol batch calls. Binance rejects the
// whole batch with -1121 without saying which symbol was bad, so on that
// error it looks the symbols up in the full exchangeInfo (cached, weight 20)
// and names the unknown ones.
func symbolsErr(ctx context.Context, c *client.Client, w io.Writer, err error, flags *rootFlags, symbols []string) error {
	if err == nil || len(symbols) < 2 || !strings.Contains(err.Error(), `"code":-1121`) {
		return marketErr(w, err, flags)
	}
	all, lerr := fetchRules(ctx, c, nil)
	if lerr != nil || len(all) == 0 {
		return marketErr(w, err, flags)
	}
	var bad []string
	for _, s := range symbols {
		if _, ok := all[s]; !ok {
			bad = append(bad, s)
		}
	}
	if len(bad) == 0 {
		return marketErr(w, err, flags)
	}
	return notFoundErr(fmt.Errorf("invalid symbol(s): %s (Binance -1121); use the upper-case pair name, e.g. BTCUSDT", strings.Join(bad, ", ")))
}

func parseF(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

// decimals returns the number of significant fractional digits in a step
// string such as "0.00100000" (3).
func decimals(step string) int {
	i := strings.IndexByte(step, '.')
	if i < 0 {
		return 0
	}
	frac := strings.TrimRight(step[i+1:], "0")
	return len(frac)
}

// floorToStep rounds value down to a multiple of step using exact rational
// arithmetic, so 0.1+0.2 style float error cannot push a value over a filter.
func floorToStep(value, step string) (string, error) {
	v, ok := new(big.Rat).SetString(strings.TrimSpace(value))
	if !ok {
		return "", fmt.Errorf("invalid number %q", value)
	}
	s, ok := new(big.Rat).SetString(strings.TrimSpace(step))
	if !ok || s.Sign() <= 0 {
		return v.FloatString(decimals(value)), nil
	}
	q := new(big.Rat).Quo(v, s)
	n := new(big.Int).Quo(q.Num(), q.Denom()) // truncation toward zero; inputs are positive
	r := new(big.Rat).Mul(new(big.Rat).SetInt(n), s)
	return r.FloatString(decimals(step)), nil
}

func ratCmp(a, b string) (int, bool) {
	x, ok1 := new(big.Rat).SetString(a)
	y, ok2 := new(big.Rat).SetString(b)
	if !ok1 || !ok2 {
		return 0, false
	}
	return x.Cmp(y), true
}

func round2(f float64) float64 { return float64(int64(f*100+0.5*sign(f))) / 100 }

func sign(f float64) float64 {
	if f < 0 {
		return -1
	}
	return 1
}

func ratFrom(s string) (*big.Rat, bool) { return new(big.Rat).SetString(s) }
