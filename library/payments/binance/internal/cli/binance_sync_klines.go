package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// binanceStoreKeyField is the composite storage key added to synced trade
// rows. Binance trade and aggregate-trade ids are only unique per symbol, so
// the key carries the symbol to keep different pairs separate.
const binanceStoreKeyField = "pp_key"

// normalizeKlineSyncItems prepares Binance market-data rows for the local
// store. Kline rows (positional JSON arrays) become named objects keyed by
// symbol, interval, and open time. Trade and aggregate-trade rows omit the
// symbol they were requested for, so it is added along with a symbol-scoped
// storage key; without it a local read cannot apply the required --symbol
// filter. Other resources pass through unchanged.
func normalizeKlineSyncItems(resource string, params map[string]string, items []json.RawMessage) []json.RawMessage {
	switch resource {
	case "klines", "ui-klines":
		return normalizeKlineRows(params, items)
	case "trades", "agg-trades":
		return normalizeTradeRows(resource, params, items)
	}
	return items
}

// klineTimeZoneField stores the timezone a candle was requested in. Binance
// shifts interval boundaries (1d and up) by timeZone, so candles from
// different timezones are different rows and must never be mixed.
const klineTimeZoneField = "timeZone"

// normalizeKlineTimeZone canonicalizes Binance's timeZone parameter so "",
// "0", "+00:00" all mean UTC ("0") and "+08:00", "08", "8" all mean "8".
// Values with minutes ("5:45") keep them.
func normalizeKlineTimeZone(tz string) string {
	tz = strings.TrimPrefix(strings.TrimSpace(tz), "+")
	if tz == "" {
		return "0"
	}
	hours, minutes, hasMinutes := strings.Cut(tz, ":")
	h, err := strconv.Atoi(hours)
	if err != nil {
		return tz
	}
	if !hasMinutes || strings.Trim(minutes, "0") == "" {
		return strconv.Itoa(h)
	}
	if strings.HasPrefix(hours, "-") && h == 0 {
		return "-0:" + minutes
	}
	return strconv.Itoa(h) + ":" + minutes
}

// binanceLocalParams adds the row-shaping request context that local reads
// must filter on: klines always filter by normalized timeZone (UTC when the
// flag is absent), so a default read never returns candles cached from
// another timezone.
func binanceLocalParams(resource string, params map[string]string) map[string]string {
	if resource != "klines" && resource != "ui-klines" {
		return params
	}
	out := make(map[string]string, len(params)+1)
	for k, v := range params {
		out[k] = v
	}
	out[klineTimeZoneField] = normalizeKlineTimeZone(params[klineTimeZoneField])
	return out
}

// binancePrepareLocalListParams prepares query parameters for local reads.
// For depth, --limit caps bid/ask levels inside the single order book rather
// than the number of stored rows, so it is parsed and removed from the row
// scan query and applied after selecting the newest matching snapshot.
func binancePrepareLocalListParams(resource string, params map[string]string) (map[string]string, int, error) {
	params = binanceLocalParams(resource, params)
	if resource != "depth" {
		return params, 0, nil
	}
	rawLimit, hasLimit := params["limit"]
	trimmedLimit := strings.TrimSpace(rawLimit)
	if !hasLimit || trimmedLimit == "" {
		return params, 0, nil
	}
	n, err := strconv.Atoi(trimmedLimit)
	if err != nil || n <= 0 {
		return nil, 0, fmt.Errorf("invalid depth limit %q: must be a positive integer", rawLimit)
	}
	if n > 5000 {
		n = 5000
	}
	out := make(map[string]string, len(params))
	for k, v := range params {
		if k == "limit" {
			continue
		}
		out[k] = v
	}
	return out, n, nil
}

// binanceFinalizeLocalDepth collapses matching local depth rows into the single
// newest order book object (highest lastUpdateId), matching the live /api/v3/depth
// response shape even when an older cache holds multiple rows for the same symbol.
func binanceFinalizeLocalDepth(items []json.RawMessage, symbol string, levelLimit int, prov DataProvenance) (json.RawMessage, DataProvenance, error) {
	if len(items) == 0 {
		if symbol != "" {
			return nil, DataProvenance{}, fmt.Errorf("no local data for \"depth\" matching symbol %q. Run 'binance-pp-cli sync' first", symbol)
		}
		return nil, DataProvenance{}, fmt.Errorf("no local data for \"depth\". Run 'binance-pp-cli sync' first")
	}
	best := items[0]
	var bestID int64
	hasBestID := false
	for _, raw := range items {
		var obj map[string]any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&obj); err != nil || obj == nil {
			continue
		}
		id, ok := jsonInt64Field(obj, "lastUpdateId")
		if !ok {
			continue
		}
		if !hasBestID || id >= bestID {
			best = raw
			bestID = id
			hasBestID = true
		}
	}
	return trimDepthLevels(best, levelLimit), prov, nil
}

func trimDepthLevels(raw json.RawMessage, limit int) json.RawMessage {
	if limit <= 0 {
		return raw
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return raw
	}
	changed := false
	for _, side := range []string{"bids", "asks"} {
		sideRaw, ok := obj[side]
		if !ok {
			continue
		}
		var levels []json.RawMessage
		if err := json.Unmarshal(sideRaw, &levels); err != nil || len(levels) <= limit {
			continue
		}
		trimmed, err := json.Marshal(levels[:limit])
		if err != nil {
			continue
		}
		obj[side] = trimmed
		changed = true
	}
	if !changed {
		return raw
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return raw
	}
	return out
}

func jsonInt64Field(obj map[string]any, key string) (int64, bool) {
	v, ok := obj[key]
	if !ok || v == nil {
		return 0, false
	}
	switch n := v.(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return i, true
		}
		if f, err := n.Float64(); err == nil {
			return int64(f), true
		}
	case float64:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	}
	return 0, false
}

// normalizeDepthSnapshot adds the requested symbol to a depth snapshot (the
// response omits it) and keys the stored row by symbol alone, so repeated
// syncs and live write-through reads replace that symbol's current book
// instead of keeping multiple snapshots per symbol.
func normalizeDepthSnapshot(params map[string]string, data json.RawMessage) json.RawMessage {
	symbol := params["symbol"]
	if symbol == "" {
		return data
	}
	var obj map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return data
	}
	if _, ok := jsonInt64Field(obj, "lastUpdateId"); !ok {
		return data
	}
	obj["symbol"] = symbol
	obj[binanceStoreKeyField] = symbol
	b, err := json.Marshal(obj)
	if err != nil {
		return data
	}
	return b
}

func normalizeTradeRows(resource string, params map[string]string, items []json.RawMessage) []json.RawMessage {
	symbol := params["symbol"]
	if symbol == "" {
		return items
	}
	idField := "id"
	if resource == "agg-trades" {
		idField = "a"
	}
	out := make([]json.RawMessage, 0, len(items))
	for _, raw := range items {
		var obj map[string]any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&obj); err != nil || obj == nil {
			out = append(out, raw)
			continue
		}
		id, ok := jsonInt64Field(obj, idField)
		if !ok {
			out = append(out, raw)
			continue
		}
		obj["symbol"] = symbol
		obj[binanceStoreKeyField] = fmt.Sprintf("%s:%d", symbol, id)
		b, err := json.Marshal(obj)
		if err != nil {
			out = append(out, raw)
			continue
		}
		out = append(out, b)
	}
	return out
}

// normalizeBinanceStoreBody applies normalizeKlineSyncItems to a live JSON
// array body before it is written through to the store, so cached live reads
// land in the same shape (and under the same keys) as synced rows.
func normalizeBinanceStoreBody(resource string, params map[string]string, data json.RawMessage) json.RawMessage {
	switch resource {
	case "depth":
		return normalizeDepthSnapshot(params, data)
	case "klines", "ui-klines", "trades", "agg-trades":
	default:
		return data
	}
	var items []json.RawMessage
	if err := json.Unmarshal(data, &items); err != nil || len(items) == 0 {
		return data
	}
	b, err := json.Marshal(normalizeKlineSyncItems(resource, params, items))
	if err != nil {
		return data
	}
	return b
}

// binanceAllUnsupportedError rejects --all on endpoints Binance pages by time
// window or id, not by an offset cursor. The shared reader cannot advance
// those, so --all would fetch one page and report it as the full range.
func binanceAllUnsupportedError(resource string) error {
	switch resource {
	case "klines", "ui-klines":
		return usageErr(fmt.Errorf("--all is not supported for %s: Binance pages candles by time window (max 1000 per request); narrow with --start-time/--end-time or use 'candles' for gap-filled history", resource))
	case "agg-trades":
		return usageErr(fmt.Errorf("--all is not supported for agg-trades: Binance pages aggregate trades by id or time (max 1000 per request); page with --from-id or --start-time/--end-time"))
	case "trades":
		return usageErr(fmt.Errorf("--all is not supported for trades: Binance returns only the most recent trades (max 1000); use --limit"))
	case "depth":
		return usageErr(fmt.Errorf("--all is not supported for depth: a depth snapshot is a single response; use --limit to choose the level count"))
	}
	return nil
}

func normalizeKlineRows(params map[string]string, items []json.RawMessage) []json.RawMessage {
	symbol, interval := params["symbol"], params["interval"]
	tz := normalizeKlineTimeZone(params[klineTimeZoneField])
	out := make([]json.RawMessage, 0, len(items))
	for _, raw := range items {
		var row []any
		if err := json.Unmarshal(raw, &row); err != nil || len(row) < 11 {
			out = append(out, raw)
			continue
		}
		var openTime, closeTime int64
		if f, ok := row[0].(float64); ok {
			openTime = int64(f)
		}
		if f, ok := row[6].(float64); ok {
			closeTime = int64(f)
		}
		obj := map[string]any{
			"id":                     fmt.Sprintf("%s:%s:%s:%d", symbol, interval, tz, openTime),
			"symbol":                 symbol,
			"interval":               interval,
			klineTimeZoneField:       tz,
			"open_time":              openTime,
			"open":                   row[1],
			"high":                   row[2],
			"low":                    row[3],
			"close":                  row[4],
			"volume":                 row[5],
			"close_time":             closeTime,
			"quote_volume":           row[7],
			"trades":                 row[8],
			"taker_buy_base_volume":  row[9],
			"taker_buy_quote_volume": row[10],
		}
		b, err := json.Marshal(obj)
		if err != nil {
			out = append(out, raw)
			continue
		}
		out = append(out, b)
	}
	return out
}
