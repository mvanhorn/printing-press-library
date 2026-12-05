package cli

import (
	"encoding/json"
	"fmt"
)

// normalizeKlineSyncItems converts Binance kline rows (positional JSON arrays)
// into named objects keyed by symbol, interval, and open time. Other
// resources pass through unchanged.
func normalizeKlineSyncItems(resource string, params map[string]string, items []json.RawMessage) []json.RawMessage {
	if resource != "klines" && resource != "ui-klines" {
		return items
	}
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
