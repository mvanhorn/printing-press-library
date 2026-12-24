// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored helpers shared by the Coinbase Exchange market-data commands.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/payments/coinbase-exchange/internal/cliutil"
)

// validGranularities are the only candle widths the Exchange accepts.
var validGranularities = map[int]bool{60: true, 300: true, 900: true, 3600: true, 21600: true, 86400: true}

// maxCandlesPerRequest is the Exchange's hard cap on candle rows per call.
const maxCandlesPerRequest = 300

// candle is one OHLCV bucket converted from the API's array row.
type candle struct {
	ID          string  `json:"id"`
	ProductID   string  `json:"product_id"`
	Granularity int     `json:"granularity"`
	Time        int64   `json:"time"`
	TimeISO     string  `json:"time_iso"`
	Low         float64 `json:"low"`
	High        float64 `json:"high"`
	Open        float64 `json:"open"`
	Close       float64 `json:"close"`
	Volume      float64 `json:"volume"`
}

// parseCandleRows converts `[[time, low, high, open, close, volume], ...]`
// rows into candle structs. Rows with fewer than six numeric cells are
// skipped. The second return value is false when data is not an array of
// arrays (for example an error object or an already-converted payload).
func parseCandleRows(data json.RawMessage, productID string, granularity int) ([]candle, bool) {
	var rows [][]json.Number
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.UseNumber()
	if err := dec.Decode(&rows); err != nil {
		return nil, false
	}
	out := make([]candle, 0, len(rows))
	for _, r := range rows {
		if len(r) < 6 {
			continue
		}
		t, err := r[0].Int64()
		if err != nil {
			f, ferr := r[0].Float64()
			if ferr != nil {
				continue
			}
			t = int64(f)
		}
		vals := make([]float64, 5)
		ok := true
		for i := 1; i <= 5; i++ {
			f, err := r[i].Float64()
			if err != nil {
				ok = false
				break
			}
			vals[i-1] = f
		}
		if !ok {
			continue
		}
		out = append(out, candle{
			ID:          fmt.Sprintf("%s:%d:%d", productID, granularity, t),
			ProductID:   productID,
			Granularity: granularity,
			Time:        t,
			TimeISO:     time.Unix(t, 0).UTC().Format(time.RFC3339),
			Low:         vals[0],
			High:        vals[1],
			Open:        vals[2],
			Close:       vals[3],
			Volume:      vals[4],
		})
	}
	return out, true
}

// candleRowsToObjects rewrites a raw candles response into an array of
// objects with a stable id so output, --select and the local store can use
// named fields. Non-array payloads pass through unchanged.
func candleRowsToObjects(data json.RawMessage, productID string, granularity int) json.RawMessage {
	rows, ok := parseCandleRows(data, productID, granularity)
	if !ok {
		return data
	}
	if granularity == 0 && len(rows) >= 2 {
		// The API picks a default width when --granularity is omitted; infer it
		// from the spacing so ids stay unique per width.
		g := inferGranularity(rows)
		for i := range rows {
			rows[i].Granularity = g
			rows[i].ID = fmt.Sprintf("%s:%d:%d", productID, g, rows[i].Time)
		}
	}
	b, err := json.Marshal(rows)
	if err != nil {
		return data
	}
	return b
}

// inferGranularity returns the smallest positive spacing between rows when it
// is a supported candle width, otherwise 0.
func inferGranularity(rows []candle) int {
	minGap := int64(0)
	for i := 1; i < len(rows); i++ {
		d := rows[i-1].Time - rows[i].Time
		if d < 0 {
			d = -d
		}
		if d > 0 && (minGap == 0 || d < minGap) {
			minGap = d
		}
	}
	if validGranularities[int(minGap)] {
		return int(minGap)
	}
	return 0
}

// CandleRowsToObjects is the exported form of candleRowsToObjects so the MCP
// products_candles tool returns the same named-field rows as the CLI.
func CandleRowsToObjects(data json.RawMessage, productID string, granularity int) json.RawMessage {
	return candleRowsToObjects(data, normalizeProductID(productID), granularity)
}

// num parses Coinbase's string-encoded decimals; blanks and junk become 0.
func num(s string) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

// round keeps output readable without hiding precision that matters.
func round(f float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(f*p) / p
}

const maxLookback = 10 * 365 * 24 * time.Hour

// parseLookback accepts Go durations plus d (days) and w (weeks) suffixes.
func parseLookback(s string) (time.Duration, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0, fmt.Errorf("empty duration")
	}
	mult := time.Duration(0)
	switch {
	case strings.HasSuffix(s, "d"):
		mult = 24 * time.Hour
	case strings.HasSuffix(s, "w"):
		mult = 7 * 24 * time.Hour
	}
	if mult > 0 {
		n, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSuffix(s, "d"), "w"), 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 {
			return 0, fmt.Errorf("invalid duration %q", s)
		}
		if n*float64(mult) > float64(maxLookback) {
			return 0, fmt.Errorf("duration %q is longer than 10 years", s)
		}
		return time.Duration(n * float64(mult)), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid duration %q (use forms like 15m, 24h, 30d)", s)
	}
	if d > maxLookback {
		return 0, fmt.Errorf("duration %q is longer than 10 years", s)
	}
	return d, nil
}

// normalizeProductID upper-cases a pair and accepts BTC/USD or btc_usd.
func normalizeProductID(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.NewReplacer("/", "-", "_", "-").Replace(s)
	return s
}

var productIDPattern = regexp.MustCompile(`^[A-Z0-9]{1,20}-[A-Z0-9]{1,20}$`)

// validateProductID normalizes a pair and rejects anything that is not a
// BASE-QUOTE symbol, so user input can never alter the request path.
func validateProductID(raw string) (string, error) {
	id := normalizeProductID(raw)
	if !productIDPattern.MatchString(id) {
		return "", usageErr(fmt.Errorf("invalid product_id %q: expected BASE-QUOTE, for example BTC-USD", raw))
	}
	return id, nil
}

// productPath builds /products/<id>/<suffix> with the id path-escaped.
func productPath(id, suffix string) string {
	return "/products/" + cliutil.EscapePathParam(id) + "/" + suffix
}

// productStats is one entry of GET /products/stats.
type productStats struct {
	Stats24h struct {
		Open   string `json:"open"`
		High   string `json:"high"`
		Low    string `json:"low"`
		Last   string `json:"last"`
		Volume string `json:"volume"`
	} `json:"stats_24hour"`
	Stats30d struct {
		Volume string `json:"volume"`
	} `json:"stats_30day"`
}

// productMeta is the subset of GET /products used for filtering.
type productMeta struct {
	ID              string `json:"id"`
	BaseCurrency    string `json:"base_currency"`
	QuoteCurrency   string `json:"quote_currency"`
	Status          string `json:"status"`
	TradingDisabled bool   `json:"trading_disabled"`
	CancelOnly      bool   `json:"cancel_only"`
	PostOnly        bool   `json:"post_only"`
	LimitOnly       bool   `json:"limit_only"`
	MinMarketFunds  string `json:"min_market_funds"`
	AuctionMode     bool   `json:"auction_mode"`
}

// fetchAllStats loads every product's 24h/30d stats in one request.
func fetchAllStats(ctx context.Context, flags *rootFlags) (map[string]productStats, error) {
	c, err := flags.newClient()
	if err != nil {
		return nil, err
	}
	data, err := c.Get(ctx, "/products/stats", map[string]string{})
	if err != nil {
		return nil, fmt.Errorf("fetching /products/stats: %w", err)
	}
	out := map[string]productStats{}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("parsing /products/stats: %w", err)
	}
	return out, nil
}

// fetchProducts loads the product catalog.
func fetchProducts(ctx context.Context, flags *rootFlags, fresh bool) ([]productMeta, json.RawMessage, error) {
	c, err := flags.newClient()
	if err != nil {
		return nil, nil, err
	}
	get := c.Get
	if fresh {
		get = c.GetNoCache
	}
	data, err := get(ctx, "/products", map[string]string{})
	if err != nil {
		return nil, nil, fmt.Errorf("fetching /products: %w", err)
	}
	var out []productMeta
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, nil, fmt.Errorf("parsing /products: %w", err)
	}
	return out, data, nil
}

// changePct is the 24h move from open to last, 0 when open is unknown.
func changePct(open, last float64) float64 {
	if open <= 0 {
		return 0
	}
	return (last - open) / open * 100
}

// toRowMaps turns any JSON-able slice into table rows for human output.
func toRowMaps(v any) []map[string]any {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var rows []map[string]any
	_ = json.Unmarshal(b, &rows)
	return rows
}

// emitRows prints rows as JSON for machines and a table for humans.
func emitRows(cmd *cobra.Command, flags *rootFlags, rows any, emptyMsg string) error {
	return emitRowsKeep(cmd, flags, rows, emptyMsg)
}

// emitRowsKeep prints rows like emitRows while preserving keep keys under
// --agent/--compact even when only a subset of rows carry them.
func emitRowsKeep(cmd *cobra.Command, flags *rootFlags, rows any, emptyMsg string, keep ...string) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFilteredKeep(cmd.OutOrStdout(), rows, flags, keep...)
	}
	maps := toRowMaps(rows)
	if len(maps) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), emptyMsg)
		return nil
	}
	return printAutoTable(cmd.OutOrStdout(), maps)
}

// sortedKeys returns map keys in stable order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// sanitizeText strips terminal control sequences from remote strings before
// they reach a human terminal.
func sanitizeText(s string) string { return cliutil.ScrubTerminal(s) }
