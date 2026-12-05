// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"testing"
	"time"
)

func testBook() *parsedBook {
	return &parsedBook{Pair: "XXBTZUSD",
		Bids: []bookLevel{{99, 1}, {98, 2}, {90, 5}},
		Asks: []bookLevel{{101, 1}, {102, 2}, {110, 5}}}
}

func TestComputeDepth(t *testing.T) {
	r := computeDepth(testBook(), []float64{1.5, 50})
	if r.Mid != 100 || r.SpreadBps != 200 {
		t.Fatalf("mid/spread = %v/%v", r.Mid, r.SpreadBps)
	}
	b := r.Bands[0]
	if b.BidBase != 1 || b.AskBase != 1 || b.Imbalance >= 0 {
		t.Fatalf("band 1.5%% = %+v", b)
	}
	if !r.Truncated {
		t.Fatalf("50%% band should report truncated book")
	}
}

func TestComputeImpact(t *testing.T) {
	r := computeImpact(testBook(), "buy", 2, 0)
	if r.FilledBase != 2 || r.AvgPrice != 101.5 || r.LevelsConsumed != 2 || r.InsufficientDepth {
		t.Fatalf("buy impact = %+v", r)
	}
	if r.SlippageBpsVsMid != 150 {
		t.Fatalf("slippage vs mid = %v", r.SlippageBpsVsMid)
	}
	s := computeImpact(testBook(), "sell", 100, 0)
	if !s.InsufficientDepth || s.FilledBase != 8 {
		t.Fatalf("sell impact = %+v", s)
	}
	n := computeImpact(testBook(), "buy", 0, 101)
	if n.FilledBase != 1 || n.LevelsConsumed != 1 {
		t.Fatalf("notional impact = %+v", n)
	}
}

func TestParseTradesAndTape(t *testing.T) {
	raw := json.RawMessage(`[["100.0","1.5",1700000000.1,"b","m","",1],["102.0","0.5",1700000001.2,"s","l","",2]]`)
	trades, err := parseTrades(raw)
	if err != nil || len(trades) != 2 || trades[0].Side != "buy" || trades[1].Type != "limit" {
		t.Fatalf("parseTrades = %+v, %v", trades, err)
	}
	r := summarizeTape("XXBTZUSD", time.Hour, time.Now(), trades, 1)
	if r.BuyVolume != 1.5 || r.SellVolume != 0.5 || r.VWAP != 100.5 || len(r.LargestPrints) != 1 || r.NetTakerFlow != 1 {
		t.Fatalf("tape = %+v", r)
	}
}

func TestBuildMovers(t *testing.T) {
	pairs := map[string]assetPairInfo{
		"XXBTZUSD": {Altname: "XBTUSD", Wsname: "XBT/USD", Status: "online"},
		"XETHZEUR": {Altname: "ETHEUR", Wsname: "ETH/EUR", Status: "online"},
	}
	tickers := map[string]tickerEntry{
		"XXBTZUSD": {A: []any{"101"}, B: []any{"99"}, C: []any{"110"}, V: []any{"1", "10"}, P: []any{"100", "100"}, O: "100"},
		"XETHZEUR": {A: []any{"2"}, B: []any{"1"}, C: []any{"1"}, V: []any{"1", "1"}, P: []any{"1", "1"}, O: "1"},
	}
	rows := buildMovers(tickers, pairs, "USD", nil)
	if len(rows) != 1 || rows[0].ChangePct != 10 || rows[0].QuoteVolume != 1000 || rows[0].SpreadBps != 200 {
		t.Fatalf("movers = %+v", rows)
	}
	watch := buildMovers(tickers, pairs, "USD", []string{"btc/usd", "ETHEUR"})
	if len(watch) != 2 {
		t.Fatalf("watchlist movers = %+v", watch)
	}
}

func TestEvaluateHealth(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	events := []maintenanceEvent{
		{EventID: 1, Title: "soon", ExpectedStartUTC: "2026-12-05T12:00:00Z", ExpectedEndUTC: "2026-12-05T13:00:00Z"},
		{EventID: 2, Title: "far", ExpectedStartUTC: "2026-12-09T12:00:00Z", ExpectedEndUTC: "2026-12-09T13:00:00Z"},
		{EventID: 3, Title: "benign", ExpectedStartUTC: "2026-12-05T11:00:00Z", ExpectedEndUTC: "2026-12-05T11:30:00Z", RecommendedAction: "continue"},
		{EventID: 1, Title: "soon", ExpectedStartUTC: "2026-12-05T12:00:00Z", ExpectedEndUTC: "2026-12-05T13:00:00Z"},
	}
	r := evaluateHealth(now, 24*time.Hour, "online", events, nil, []pairHealth{{Pair: "XBT/USD", Status: "online", OK: true}})
	if r.Go || len(r.Reasons) != 1 || len(r.Warnings) != 1 || len(r.Maintenance) != 2 {
		t.Fatalf("health = %+v", r)
	}
	ok := evaluateHealth(now, time.Hour, "online", events, nil, nil)
	if !ok.Go {
		t.Fatalf("1h horizon should be go: %+v", ok)
	}
	bad := evaluateHealth(now, time.Hour, "cancel_only", nil, nil, []pairHealth{{Pair: "X", Status: "limit_only"}})
	if bad.Go || len(bad.Reasons) != 2 {
		t.Fatalf("degraded health = %+v", bad)
	}
}

func TestResampleAndIntervals(t *testing.T) {
	src := []candle{
		{Time: 0, Open: 1, High: 2, Low: 1, Close: 2, VWAP: 1.5, Volume: 2, Count: 1, Final: true},
		{Time: 3600, Open: 2, High: 3, Low: 1, Close: 3, VWAP: 2.5, Volume: 2, Count: 1, Final: true},
		{Time: 7200, Open: 3, High: 4, Low: 3, Close: 4, VWAP: 3.5, Volume: 1, Count: 1, Final: true},
	}
	out := resample(src, 60, 120)
	if len(out) != 2 || out[0].High != 3 || out[0].Close != 3 || out[0].VWAP != 2 || !out[0].Complete || out[1].Complete {
		t.Fatalf("resample = %+v", out)
	}
	for in, want := range map[string]int{"60": 60, "4h": 240, "1d": 1440, "1w": 10080} {
		if got, err := parseIntervalMinutes(in); err != nil || got != want {
			t.Fatalf("parseIntervalMinutes(%q) = %d, %v", in, got, err)
		}
	}
	if canonPair("btc/usd") != "XBTUSD" || canonPair("eth-usd") != "ETHUSD" {
		t.Fatalf("canonPair mismatch")
	}
}

func TestReviewRegressions(t *testing.T) {
	if canonPair("XXBTZUSD") != "XBTUSD" || canonPair("XETHZEUR") != "ETHEUR" || canonPair("SOLUSD") != "SOLUSD" {
		t.Fatalf("canonPair internal names")
	}
	src := []candle{{Time: 0, Volume: 1, VWAP: 1}, {Time: 3600, Volume: 1, VWAP: 1}}
	out := resampleAt(src, 60, 120, 7199)
	if out[0].Complete {
		t.Fatalf("bucket whose period has not ended must not be complete")
	}
	same := resampleAt([]candle{{Time: 0, Final: true}, {Time: 3600}}, 60, 60, 3700)
	if !same[0].Complete || same[1].Complete {
		t.Fatalf("forming bar must be incomplete: %+v", same)
	}
	r := summarizeTape("X", time.Minute, time.Now(), nil, 5)
	if r.LargestPrints == nil {
		t.Fatalf("largest_prints must be [] not null")
	}
	h := evaluateHealth(time.Now(), time.Hour, "online", []maintenanceEvent{{EventID: 9, ExpectedStartUTC: "soon"}}, nil, nil)
	if h.Go {
		t.Fatalf("unreadable maintenance schedule must block")
	}
}

func TestGreptileCandleFixes(t *testing.T) {
	// A bar saved while forming must not turn complete just because time passed.
	out := resampleAt([]candle{{Time: 0, Volume: 1, VWAP: 1}}, 60, 60, 99999)
	if out[0].Complete {
		t.Fatalf("non-final bar reported complete")
	}
	agg := resampleAt([]candle{{Time: 0, Final: true, Volume: 1, VWAP: 1}, {Time: 3600, Volume: 1, VWAP: 1}}, 60, 120, 99999)
	if agg[0].Complete {
		t.Fatalf("bucket with a non-final source bar reported complete")
	}
	agg = resampleAt([]candle{{Time: 0, Final: true, Volume: 1, VWAP: 1}, {Time: 3600, Final: true, Volume: 1, VWAP: 1}}, 60, 120, 99999)
	if !agg[0].Complete {
		t.Fatalf("fully final bucket should be complete")
	}
	if got := pickCandleSource([]int{240, 60}, map[int]int64{240: 5000, 60: 100}, 240); got != 60 {
		t.Fatalf("expected longer hourly history, got %d", got)
	}
	if got := pickCandleSource([]int{240, 60}, map[int]int64{240: 100, 60: 100}, 240); got != 240 {
		t.Fatalf("tie should keep larger interval, got %d", got)
	}
}

func TestMergeCandleSourcesKeepsNewerCoarseBars(t *testing.T) {
	// Hourly history is older; a later 4h pull has a newer, complete bucket.
	raw := map[int][]candle{
		240: {{Time: 28800, Close: 9, Volume: 1, VWAP: 9, Final: true, FetchedAt: 99999}},
		60:  {{Time: 0, Close: 1, Volume: 1, VWAP: 1, Final: true, FetchedAt: 20000}, {Time: 14400, Close: 2, Volume: 1, VWAP: 2, Final: true, FetchedAt: 20000}},
	}
	out := mergeCandleSources([]int{240, 60}, raw, 240, 99999)
	if len(out) != 3 || out[0].Time != 0 || out[2].Close != 9 || !out[2].Complete {
		t.Fatalf("merge = %+v", out)
	}
}

func TestMergeCandleSourcesFinerBarsCoverStart(t *testing.T) {
	// Greptile scenario 1: 4h pulled at 08:05, hourly pulled through 11:05.
	// The hourly bars cover the bucket start, so the bucket is rebuilt from them.
	day := int64(1796428800)
	at := func(h, m int64) int64 { return day + h*3600 + m*60 }
	raw := map[int][]candle{240: {{Time: at(8, 0), Open: 100, High: 101, Low: 99, Close: 100, Volume: 1, VWAP: 100, FetchedAt: at(8, 5)}}}
	for h := int64(8); h <= 11; h++ {
		raw[60] = append(raw[60], candle{Time: at(h, 0), Open: 100, High: float64(102 + h), Low: 98, Close: float64(100 + h), Volume: 2, VWAP: 100, Final: h < 11, FetchedAt: at(11, 5)})
	}
	out := mergeCandleSources([]int{240, 60}, raw, 240, at(11, 30))
	if len(out) != 1 || out[0].Close != 111 || out[0].Volume != 8 || out[0].High != 113 || out[0].Complete || out[0].FetchedAt != at(11, 5) {
		t.Fatalf("expected hourly rebuild, got %+v", out)
	}
}

func TestMergeCandleSourcesExtendsSnapshotWithRecentFineBars(t *testing.T) {
	// Greptile scenario 2: daily pulled at 19:00, 1-minute pulled at 20:05
	// keeping only recent bars (from 08:05). The daily snapshot keeps the open
	// and earlier volume; minute bars from 19:00 on extend it.
	day := int64(1796428800)
	at := func(h, m int64) int64 { return day + h*3600 + m*60 }
	raw := map[int][]candle{1440: {{Time: day, Open: 50, High: 60, Low: 40, Close: 55, Volume: 1000, VWAP: 50, FetchedAt: at(19, 0)}}}
	for ts := at(8, 5); ts <= at(20, 4); ts += 60 {
		c := candle{Time: ts, Open: 55, High: 56, Low: 54, Close: 55, Volume: 1, VWAP: 55, Final: true, FetchedAt: at(20, 5)}
		if ts == at(19, 30) {
			c.High = 70
		}
		if ts == at(20, 4) {
			c.Close, c.Low = 57, 30
		}
		raw[1] = append(raw[1], c)
	}
	out := mergeCandleSources([]int{1440, 1}, raw, 1440, at(20, 10))
	if len(out) != 1 {
		t.Fatalf("buckets = %d", len(out))
	}
	got := out[0]
	if got.Open != 50 || got.High != 70 || got.Low != 30 || got.Close != 57 || got.Volume != 1065 || got.FetchedAt != at(20, 5) || got.Complete {
		t.Fatalf("expected daily snapshot extended by 65 minute bars, got %+v", got)
	}
}

func TestMergeCandleSourcesStraddlingBarProRata(t *testing.T) {
	// Daily snapshot fetched at 19:00:30; the 19:00 minute bar straddles it
	// and contributes half of its volume. The bucket is flagged approximate.
	day := int64(1796428800)
	snap := day + 19*3600 + 30
	raw := map[int][]candle{1440: {{Time: day, Open: 50, High: 60, Low: 40, Close: 55, Volume: 1000, VWAP: 50, FetchedAt: snap}}}
	raw[1] = []candle{
		{Time: day + 19*3600, Open: 55, High: 56, Low: 54, Close: 55, Volume: 10, VWAP: 55, Count: 4, Final: true, FetchedAt: snap + 600},
		{Time: day + 19*3600 + 60, Open: 55, High: 58, Low: 54, Close: 57, Volume: 2, VWAP: 56, Count: 1, Final: true, FetchedAt: snap + 600},
	}
	out := mergeCandleSources([]int{1440, 1}, raw, 1440, snap+700)
	got := out[0]
	if got.Volume != 1007 || got.Close != 57 || !got.VolumeApproximate || got.CoverageGap || got.Complete || got.Count != 3 {
		t.Fatalf("expected pro-rata straddle (volume 1007) flagged approximate, got %+v", got)
	}
}

func TestMergeCandleSourcesNoSourceCoversStartIsGap(t *testing.T) {
	// Only recent minute bars exist for the day: not a full daily candle.
	day := int64(1796428800)
	var bars []candle
	for ts := day + 8*3600; ts < day+86400; ts += 60 {
		bars = append(bars, candle{Time: ts, Open: 1, High: 1, Low: 1, Close: 1, Volume: 1, VWAP: 1, Final: true, FetchedAt: day + 86400 + 60})
	}
	out := mergeCandleSources([]int{1}, map[int][]candle{1: bars}, 1440, day+2*86400)
	if len(out) != 1 || !out[0].CoverageGap || out[0].Complete {
		t.Fatalf("expected coverage_gap and incomplete, got %+v", out[0])
	}
}

func TestMergeCandleSourcesIgnoresFinerBarsFetchedBeforeSnapshot(t *testing.T) {
	// Greptile scenario: 1-minute pulled at 19:00:20, daily pulled at 19:00:30.
	// The 19:00 minute bar spans the snapshot time but is older data, so the
	// daily snapshot's close and volume must stand.
	day := int64(1796428800)
	minuteAt, dailyAt := day+19*3600+20, day+19*3600+30
	raw := map[int][]candle{
		1440: {{Time: day, Open: 50, High: 60, Low: 40, Close: 58, Volume: 1000, VWAP: 50, FetchedAt: dailyAt}},
		1:    {{Time: day + 19*3600, Open: 55, High: 56, Low: 54, Close: 55, Volume: 10, VWAP: 55, Count: 4, FetchedAt: minuteAt}},
	}
	out := mergeCandleSources([]int{1440, 1}, raw, 1440, dailyAt+60)
	got := out[0]
	if got.Close != 58 || got.Volume != 1000 || got.VolumeApproximate || got.FetchedAt != dailyAt {
		t.Fatalf("older minute data must not roll back the daily snapshot, got %+v", got)
	}
}
