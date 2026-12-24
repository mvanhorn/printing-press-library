// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
	"time"
)

func TestFloorToStep(t *testing.T) {
	cases := []struct{ v, step, want string }{
		{"67123.456", "0.01000000", "67123.45"},
		{"0.00012345", "0.00001000", "0.00012"},
		{"0.3", "0.1", "0.3"},
		{"5", "1.00000000", "5"},
		{"0.000001", "0.00001000", "0.00000"},
	}
	for _, c := range cases {
		got, err := floorToStep(c.v, c.step)
		if err != nil || got != c.want {
			t.Errorf("floorToStep(%s,%s)=%q,%v want %q", c.v, c.step, got, err, c.want)
		}
	}
	if _, err := floorToStep("abc", "0.01"); err == nil {
		t.Error("expected error for non-numeric input")
	}
}

func testRules() symbolRules {
	return symbolRules{Symbol: "BTCUSDT", Status: "TRADING", TickSize: "0.01000000", MinPrice: "0.01000000", MaxPrice: "1000000.00000000", StepSize: "0.00001000", MinQty: "0.00001000", MaxQty: "9000.00000000", MinNotional: "5.00000000", MaxNotional: "9000000.00000000"}
}

func TestCheckOrder(t *testing.T) {
	ok, err := checkOrder(testRules(), "67123.456", "0.00012345")
	if err != nil || ok.Valid == nil || !*ok.Valid || ok.RoundedPrice != "67123.45" || ok.RoundedQty != "0.00012" {
		t.Fatalf("valid order: %+v err=%v", ok, err)
	}
	bad, err := checkOrder(testRules(), "1", "0.000001")
	if err != nil || bad.Valid == nil || *bad.Valid {
		t.Fatalf("expected invalid order, got %+v", bad)
	}
	fails := map[string]bool{}
	for _, c := range bad.Checks {
		if !c.Pass {
			fails[c.Filter] = true
		}
	}
	if !fails["LOT_SIZE"] || !fails["NOTIONAL"] || fails["PRICE_FILTER"] {
		t.Fatalf("unexpected failing filters %v", fails)
	}
	none, _ := checkOrder(testRules(), "", "")
	if none.Valid != nil || len(none.Checks) != 0 {
		t.Fatalf("rules-only lookup should not validate: %+v", none)
	}
}

func TestFlattenRulesLegacyMinNotional(t *testing.T) {
	r := flattenRules(exchangeInfoSymbol{Symbol: "OLD", Filters: []map[string]interface{}{{"filterType": "MIN_NOTIONAL", "minNotional": "10.0"}, {"filterType": "LOT_SIZE", "stepSize": "0.1", "minQty": "0.1", "maxQty": "100"}}})
	if r.MinNotional != "10.0" || r.StepSize != "0.1" {
		t.Fatalf("flattenRules = %+v", r)
	}
}

func TestNormalizeSymbols(t *testing.T) {
	got := normalizeSymbols([]string{"btc/usdt", "ETHUSDT,eth-usdt", " sol_usdt "})
	want := []string{"BTCUSDT", "ETHUSDT", "SOLUSDT"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func testBook() orderBook {
	b, _ := parseOrderBook([]byte(`{"lastUpdateId":1,"bids":[["99","1"],["98","2"],["90","5"]],"asks":[["101","1"],["102","2"],["110","5"]]}`))
	return b
}

func TestBookMath(t *testing.T) {
	b := testBook()
	mid, spread, ok := bookMid(b)
	if !ok || mid != 100 || spread != 2 {
		t.Fatalf("mid=%v spread=%v", mid, spread)
	}
	band := bandLiquidity(b, 2)
	if band.BidQuote != 99+196 || band.AskQuote != 101+204 || band.Truncated {
		t.Fatalf("band 2%% = %+v", band)
	}
	if wide := bandLiquidity(b, 50); !wide.Truncated {
		t.Fatalf("50%% band should be flagged truncated")
	}
	f := estimateFill(b, "buy", 101+204)
	if !f.FullyFilled || f.WorstPrice != 102 || math.Abs(f.FilledBase-3) > 1e-9 {
		t.Fatalf("buy fill = %+v", f)
	}
	if f.SlippageBps <= 0 {
		t.Fatalf("buy slippage should be positive: %+v", f)
	}
	huge := estimateFill(b, "sell", 1e9)
	if huge.FullyFilled {
		t.Fatalf("fill larger than book must not report fully filled")
	}
}

func TestRangePosition(t *testing.T) {
	if rangePosition(50, 0, 100) != 0.5 || rangePosition(150, 0, 100) != 1 || rangePosition(5, 10, 10) != 0 {
		t.Fatal("rangePosition bounds wrong")
	}
}

func TestCandleGapMath(t *testing.T) {
	step := int64(time.Hour / time.Millisecond)
	exp := expectedOpenTimes(0, 5*step, step, 0)
	if len(exp) != 5 {
		t.Fatalf("expected 5 bars, got %d", len(exp))
	}
	have := map[int64]bool{0: true, 3 * step: true}
	got := missingRanges(exp, have, step)
	want := [][2]int64{{step, 2 * step}, {4 * step, 4 * step}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("missingRanges = %v want %v", got, want)
	}
	// A bar still open at end is not expected.
	if n := len(expectedOpenTimes(0, 5*step-1, step, 0)); n != 4 {
		t.Fatalf("open bar counted: %d", n)
	}
}

func TestParseLookback(t *testing.T) {
	for in, want := range map[string]time.Duration{"7d": 7 * 24 * time.Hour, "2w": 14 * 24 * time.Hour, "90m": 90 * time.Minute} {
		if got, err := parseLookback(in); err != nil || got != want {
			t.Errorf("parseLookback(%s)=%v,%v", in, got, err)
		}
	}
	if _, err := parseLookback("soon"); err == nil {
		t.Error("expected error")
	}
}

func TestParseKlines(t *testing.T) {
	cs, err := parseKlines([]byte(`[[1700000000000,"1.0","2.0","0.5","1.5","10",1700003599999,"15",42,"5","7","0"]]`))
	if err != nil || len(cs) != 1 || cs[0].Close != "1.5" || cs[0].Trades != 42 || cs[0].OpenTimeISO == "" {
		t.Fatalf("parseKlines = %+v %v", cs, err)
	}
}

func TestExpectedOpenTimes3dOffset(t *testing.T) {
	step := int64(3 * 86_400_000)
	off := klineGridOffset["3d"]
	exp := expectedOpenTimes(0, 10*86_400_000, step, off)
	// 3d bars open at day 1, 4, 7 (relative to epoch); day 7 bar closes at day 10.
	want := []int64{86_400_000, 4 * 86_400_000}
	if len(exp) < 2 || exp[0] != want[0] || exp[1] != want[1] {
		t.Fatalf("3d grid = %v, want prefix %v", exp, want)
	}
}

func TestParseLookbackCap(t *testing.T) {
	if _, err := parseLookback("20y"); err == nil {
		t.Fatal("expected error for 20y lookback")
	}
	if _, err := parseLookback("100000h"); err == nil {
		t.Fatal("expected error for 100000h lookback")
	}
	if _, err := parseLookback("30d"); err != nil {
		t.Fatalf("30d: %v", err)
	}
}

func TestNormalizeKlineSyncItems(t *testing.T) {
	raw := json.RawMessage(`[1700000000000,"1.0","2.0","0.5","1.5","10",1700003599999,"15",3,"4","6","0"]`)
	got := normalizeKlineSyncItems("klines", map[string]string{"symbol": "BTCUSDT", "interval": "1h"}, []json.RawMessage{raw})
	var obj map[string]any
	if err := json.Unmarshal(got[0], &obj); err != nil {
		t.Fatalf("not an object: %s", got[0])
	}
	if obj["id"] != "BTCUSDT:1h:0:1700000000000" || obj["timeZone"] != "0" || obj["close"] != "1.5" {
		t.Fatalf("unexpected %v", obj)
	}
	if out := normalizeKlineSyncItems("trades", nil, []json.RawMessage{raw}); string(out[0]) != string(raw) {
		t.Fatal("non-kline resource changed")
	}
}
