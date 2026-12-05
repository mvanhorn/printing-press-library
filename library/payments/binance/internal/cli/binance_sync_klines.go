package cli

import (
	"encoding/json"
	"fmt"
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
		if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
			out = append(out, raw)
			continue
		}
		id, ok := obj[idField].(float64)
		if !ok {
			out = append(out, raw)
			continue
		}
		obj["symbol"] = symbol
		obj[binanceStoreKeyField] = fmt.Sprintf("%s:%d", symbol, int64(id))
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
			"id":                     fmt.Sprintf("%s:%s:%d", symbol, interval, openTime),
			"symbol":                 symbol,
			"interval":               interval,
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
