// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/payments/kraken/internal/cliutil/testenv"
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

func TestMergeCandleSourcesKeepsSnapshotOverGappyFinerData(t *testing.T) {
	// Greptile P1 scenario: pull 1m at 00:05 (00:00..00:04), daily snapshot at
	// 18:00, then 1m again at 20:05 (Kraken's 720-bar window starts at 08:05,
	// leaving an 8-hour hole 00:05..08:04). The daily snapshot must NOT be
	// replaced by the gappy 1m data; it must be kept and extended with 18:00..20:04.
	day := int64(1796428800)
	at := func(h, m int64) int64 { return day + h*3600 + m*60 }

	raw := map[int][]candle{
		1440: {{
			Time: day, Open: 50, High: 95, Low: 35, Close: 60,
			Volume: 10000, VWAP: 62, Count: 500, FetchedAt: at(18, 0),
		}},
	}
	// Early 1m pull at 00:05: 00:00..00:04
	for ts := at(0, 0); ts <= at(0, 4); ts += 60 {
		raw[1] = append(raw[1], candle{
			Time: ts, Open: 50, High: 51, Low: 49, Close: 50,
			Volume: 1, VWAP: 50, Count: 1, Final: true, FetchedAt: at(0, 5),
		})
	}
	// Later 1m pull at 20:05: 08:05..20:04 (720 bars; 00:05..08:04 missing!)
	for ts := at(8, 5); ts <= at(20, 4); ts += 60 {
		c := candle{
			Time: ts, Open: 60, High: 61, Low: 59, Close: 60,
			Volume: 2, VWAP: 60, Count: 1, Final: true, FetchedAt: at(20, 5),
		}
		if ts == at(19, 0) {
			c.High = 99 // new high after snapshot
		}
		if ts == at(20, 4) {
			c.Close = 65
		}
		raw[1] = append(raw[1], c)
	}

	out := mergeCandleSources([]int{1440, 1}, raw, 1440, at(20, 10))
	if len(out) != 1 {
		t.Fatalf("expected 1 bucket, got %d", len(out))
	}
	got := out[0]
	// 18:00..20:04 inclusive is 125 minute bars * volume 2 = 250.
	if got.Open != 50 || got.High != 99 || got.Low != 35 || got.Close != 65 || got.Volume != 10250 || got.CoverageGap || got.VolumeApproximate || got.Complete || got.FetchedAt != at(20, 5) {
		t.Fatalf("expected daily snapshot preserved and extended by 125 bars, got %+v", got)
	}
}

func TestMergeCandleSourcesFlagsInternalGaps(t *testing.T) {
	day := int64(1796428800)
	at := func(h, m int64) int64 { return day + h*3600 + m*60 }

	// Case 1: only 1m data with an internal hole (00:00..00:04 and 08:05..08:10).
	var gappy []candle
	for ts := at(0, 0); ts <= at(0, 4); ts += 60 {
		gappy = append(gappy, candle{Time: ts, Open: 50, High: 51, Low: 49, Close: 50, Volume: 1, VWAP: 50, Final: true, FetchedAt: at(0, 5)})
	}
	for ts := at(8, 5); ts <= at(8, 10); ts += 60 {
		gappy = append(gappy, candle{Time: ts, Open: 60, High: 61, Low: 59, Close: 60, Volume: 1, VWAP: 60, Final: true, FetchedAt: at(8, 15)})
	}
	out := mergeCandleSources([]int{1}, map[int][]candle{1: gappy}, 1440, at(9, 0))
	if len(out) != 1 || !out[0].CoverageGap || out[0].Complete {
		t.Fatalf("internal hole in sole source must set coverage_gap, got %+v", out)
	}

	// Case 2: daily snapshot at 06:00 + 1m bars at 00:00..00:04 and 08:05..08:10.
	// Gap between 06:00 and 08:05 must be flagged as coverage_gap while keeping
	// the daily snapshot's 00:00..06:00 volume and extremes.
	out = mergeCandleSources([]int{1440, 1}, map[int][]candle{
		1440: {{Time: day, Open: 50, High: 80, Low: 40, Close: 55, Volume: 500, VWAP: 55, FetchedAt: at(6, 0)}},
		1:    gappy,
	}, 1440, at(9, 0))
	if len(out) != 1 || out[0].High != 80 || out[0].Low != 40 || out[0].Volume != 506 || !out[0].CoverageGap || out[0].Complete {
		t.Fatalf("gap between snapshot and extending bars must set coverage_gap while preserving snapshot, got %+v", out)
	}

	// Case 3: non-final middle bar followed by later bars leaves an unrecorded
	// gap before the next bar starts.
	nonFinalMid := []candle{
		{Time: at(0, 0), Open: 10, High: 10, Low: 10, Close: 10, Volume: 1, VWAP: 10, Final: false, FetchedAt: at(0, 0) + 30},
		{Time: at(0, 1), Open: 11, High: 11, Low: 11, Close: 11, Volume: 1, VWAP: 11, Final: true, FetchedAt: at(0, 5)},
	}
	out = mergeCandleSources([]int{1}, map[int][]candle{1: nonFinalMid}, 60, at(1, 0))
	if len(out) != 1 || !out[0].CoverageGap || out[0].Complete {
		t.Fatalf("non-final bar followed by later bars must set coverage_gap, got %+v", out)
	}
}

func TestCandlesCLISqlitePreservesSnapshotOverGappyMinutes(t *testing.T) {
	testenv.Isolate(t)
	dbPath := filepath.Join(t.TempDir(), "candles.db")
	db, err := openCandleStore(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("openCandleStore: %v", err)
	}
	day := int64(1796428800)
	at := func(h, m int64) int64 { return day + h*3600 + m*60 }
	insert := func(intervalMin int, ts int64, o, h, l, c, vwap, vol float64, cnt int64, fetchedAt int64) {
		t.Helper()
		if _, err := db.DB().Exec(`INSERT INTO kraken_candles
			(pair, interval_min, ts, open, high, low, close, vwap, volume, count, fetched_at)
			VALUES ('XBTUSD',?,?,?,?,?,?,?,?,?,?)`,
			intervalMin, ts, o, h, l, c, vwap, vol, cnt, fetchedAt); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	for ts := at(0, 0); ts <= at(0, 4); ts += 60 {
		insert(1, ts, 50, 51, 49, 50, 50, 1, 1, at(0, 5))
	}
	insert(1440, day, 50, 95, 35, 60, 62, 10000, 500, at(18, 0))
	for ts := at(8, 5); ts <= at(20, 4); ts += 60 {
		hi, cl := 61.0, 60.0
		if ts == at(19, 0) {
			hi = 99
		}
		if ts == at(20, 4) {
			cl = 65
		}
		insert(1, ts, 60, hi, 59, cl, 60, 2, 1, at(20, 5))
	}
	_ = db.Close()

	cmd := RootCmd()
	cmd.SetArgs([]string{"candles", "BTC/USD", "--interval", "1d", "--db", dbPath, "--json"})
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("candles execute: %v\nstderr: %s", err, stderr.String())
	}
	var got []candle
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal candles output: %v\nraw: %s", err, stdout.String())
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 daily bar, got %d: %+v", len(got), got)
	}
	if got[0].High != 99 || got[0].Low != 35 || got[0].Close != 65 || got[0].Volume != 10250 || got[0].CoverageGap {
		t.Fatalf("expected preserved daily snapshot extended to 20:04, got %+v", got[0])
	}
}

func TestParseBandsRejectsNaNAndInfBeforeAPICall(t *testing.T) {
	for _, bad := range []string{"NaN", "nan", "+Inf", "-Inf", "Inf", "0", "-1", "51", "0.5,NaN", "", ",,,"} {
		if _, err := parseBands(bad); err == nil {
			t.Fatalf("parseBands(%q) expected error, got nil", bad)
		}
	}
	got, err := parseBands("0.1%, 0.5, 1%")
	if err != nil || len(got) != 3 || got[0] != 0.1 || got[1] != 0.5 || got[2] != 1 {
		t.Fatalf("parseBands valid input = %v, %v", got, err)
	}

	// End-to-end CLI check: book depth --bands NaN must fail with usage error
	// (exit 2) without hitting the HTTP server.
	testenv.Isolate(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"error":[],"result":{}}`))
	}))
	defer srv.Close()
	t.Setenv("KRAKEN_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"book", "depth", "BTC/USD", "--bands", "NaN", "--json"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	err = cmd.Execute()
	if err == nil {
		t.Fatalf("expected usage error for --bands NaN, got nil")
	}
	if code := ExitCode(err); code != 2 {
		t.Fatalf("expected exit code 2 for --bands NaN, got %d (%v)", code, err)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 API calls for invalid --bands NaN, got %d", hits.Load())
	}
}

func TestSiblingFloatAndInputValidation(t *testing.T) {
	// parseWindow rejects NaNd, Infd, overflow, zero/negative days.
	for _, bad := range []string{"NaNd", "Infd", "+Infd", "-Infd", "0d", "-1d", "1e30d", "1e-20d", "0s", "-5m"} {
		if _, err := parseWindow(bad); err == nil {
			t.Fatalf("parseWindow(%q) expected error, got nil", bad)
		}
	}
	if d, err := parseWindow("1.5d"); err != nil || d != 36*time.Hour {
		t.Fatalf("parseWindow(1.5d) = %v, %v", d, err)
	}

	// num ignores NaN/Inf strings so JSON marshaling never fails.
	for _, raw := range []any{"NaN", "Inf", "-Inf"} {
		if v := num(raw); v != 0 {
			t.Fatalf("num(%v) = %v, want 0", raw, v)
		}
	}

	// movers --min-volume NaN / Inf / negative must fail with exit 2 before HTTP calls.
	testenv.Isolate(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"error":[],"result":{}}`))
	}))
	defer srv.Close()
	t.Setenv("KRAKEN_BASE_URL", srv.URL)

	for _, bad := range []string{"NaN", "+Inf", "-1"} {
		cmd := RootCmd()
		cmd.SetArgs([]string{"movers", "--min-volume", bad, "--json"})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		err := cmd.Execute()
		if err == nil || ExitCode(err) != 2 {
			t.Fatalf("movers --min-volume %s: err=%v exit=%d, want exit 2", bad, err, ExitCode(err))
		}
	}
	// candles --limit -1 must fail with exit 2.
	cmd := RootCmd()
	cmd.SetArgs([]string{"candles", "BTC/USD", "--limit", "-1"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err == nil || ExitCode(err) != 2 {
		t.Fatalf("candles --limit -1: err=%v exit=%d, want exit 2", err, ExitCode(err))
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 API calls for invalid flags, got %d", hits.Load())
	}
}

func TestTapeHonorsContextCancellationDuringPaging(t *testing.T) {
	testenv.Isolate(t)
	// Return 1000 trades whose oldest trade is still newer than window start,
	// forcing the pagination loop to enter its inter-page wait.
	nowSec := float64(time.Now().Unix())
	rows := make([][]any, 1000)
	for i := range rows {
		rows[i] = []any{"100.0", "1.0", nowSec - 10 + float64(i)*0.001, "b", "m", "", i + 1}
	}
	payload, err := json.Marshal(map[string]any{
		"error": []string{},
		"result": map[string]any{
			"XXBTZUSD": rows,
			"last":     fmt.Sprintf("%d", time.Now().UnixNano()),
		},
	})
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var requests atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()
	t.Setenv("KRAKEN_BASE_URL", srv.URL)

	// Cancel only once the first page is parsed and the paging wait is running.
	wait := tapePageWait
	t.Cleanup(func() { tapePageWait = wait })
	waits := 0
	var waited time.Duration
	tapePageWait = func(ctx context.Context) error {
		waits++
		start := time.Now()
		time.AfterFunc(20*time.Millisecond, cancel)
		err := wait(ctx)
		waited = time.Since(start)
		return err
	}

	cmd := RootCmd()
	cmd.SetArgs([]string{"tape", "BTC/USD", "--window", "1h", "--max-pages", "2", "--json"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	err = cmd.ExecuteContext(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if waits != 1 || requests.Load() != 1 {
		t.Fatalf("want one page then one interrupted wait, got %d requests and %d waits", requests.Load(), waits)
	}
	if waited > 500*time.Millisecond {
		t.Fatalf("tape wait did not abort on context cancel (took %v)", waited)
	}
}

func TestHealthFailsClosedOnMalformedMaintenanceSchedule(t *testing.T) {
	testenv.Isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/public/SystemStatus":
			_, _ = w.Write([]byte(`{"error":[],"result":{"status":"online","upcoming_maintenance":[],"emergency":[]}}`))
		case "/public/MaintenanceSchedule":
			_, _ = w.Write([]byte(`{"error":[],"result":"not-an-object"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("KRAKEN_BASE_URL", srv.URL)

	cmd := RootCmd()
	cmd.SetArgs([]string{"health", "--json"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err == nil {
		t.Fatalf("expected error on malformed MaintenanceSchedule response, got nil")
	}
}

func TestHealthPairWithoutStatusIsNoGo(t *testing.T) {
	for name, tc := range map[string]struct {
		pair   string
		wantGo bool
	}{
		"missing": {`{"wsname":"XBT/USD"}`, false},
		"empty":   {`{"wsname":"XBT/USD","status":""}`, false},
		"online":  {`{"wsname":"XBT/USD","status":"online"}`, true},
	} {
		t.Run(name, func(t *testing.T) {
			testenv.Isolate(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/public/SystemStatus":
					_, _ = w.Write([]byte(`{"error":[],"result":{"status":"online","upcoming_maintenance":[],"emergency":[]}}`))
				case "/public/MaintenanceSchedule":
					_, _ = w.Write([]byte(`{"error":[],"result":{"events":[]}}`))
				case "/public/AssetPairs":
					_, _ = w.Write([]byte(`{"error":[],"result":{"XXBTZUSD":` + tc.pair + `}}`))
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			t.Setenv("KRAKEN_BASE_URL", srv.URL)

			cmd := RootCmd()
			cmd.SetArgs([]string{"health", "--pairs", "BTC/USD", "--json"})
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&bytes.Buffer{})
			err := cmd.Execute()
			if tc.wantGo {
				if err != nil {
					t.Fatalf("online pair: %v", err)
				}
				return
			}
			if ExitCode(err) != 1 || !strings.Contains(err.Error(), `status is "unknown"`) {
				t.Fatalf("want a no-go naming the unknown status, got exit %d: %v\n%s", ExitCode(err), err, out.String())
			}
		})
	}
}
