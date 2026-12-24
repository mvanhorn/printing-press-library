// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package mcp

import (
	"encoding/json"
	"testing"
)

func TestMCPCandlesReturnNamedFields(t *testing.T) {
	raw := json.RawMessage(`[[1700003600,1,3,2,2.5,10],[1700000000,0.5,2,1,2,4]]`)
	out := applyMCPResponseTransform("/products/{product_id}/candles", raw, map[string]any{"product_id": "btc-usd", "granularity": float64(3600)})
	var rows []map[string]any
	if err := json.Unmarshal(out, &rows); err != nil {
		t.Fatalf("candles should be objects, got %s: %v", out, err)
	}
	if len(rows) != 2 || rows[0]["id"] != "BTC-USD:3600:1700003600" || rows[0]["close"] != 2.5 || rows[0]["time"] != float64(1700003600) {
		t.Fatalf("unexpected row shape: %v", rows[0])
	}
	other := json.RawMessage(`[[1,2]]`)
	if string(applyMCPResponseTransform("/products/{product_id}/trades", other, nil)) != string(other) {
		t.Fatal("non-candle tools must pass through unchanged")
	}
}
