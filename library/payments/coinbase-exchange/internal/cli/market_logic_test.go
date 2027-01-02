// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

func TestParseCandleRows(t *testing.T) {
	data := json.RawMessage(`[[1700003600,1,3,2,2.5,10],[1700000000,0.5,2,1,2,4],[1,2]]`)
	rows, ok := parseCandleRows(data, "BTC-USD", 3600)
	if !ok || len(rows) != 2 {
		t.Fatalf("got ok=%v len=%d, want 2 rows", ok, len(rows))
	}
	if rows[0].ID != "BTC-USD:3600:1700003600" || rows[0].Close != 2.5 || rows[0].Low != 1 || rows[0].High != 3 || rows[0].Open != 2 || rows[0].Volume != 10 {
		t.Fatalf("row mapped wrong: %+v", rows[0])
	}
	if _, ok := parseCandleRows(json.RawMessage(`{"message":"NotFound"}`), "X", 60); ok {
		t.Fatal("object payload should not parse as candle rows")
	}
}

func TestCandleRowsToObjectsInfersGranularity(t *testing.T) {
	out := candleRowsToObjects(json.RawMessage(`[[1700000300,1,1,1,1,1],[1700000000,1,1,1,1,1]]`), "ETH-USD", 0)
	var rows []candle
	if err := json.Unmarshal(out, &rows); err != nil {
		t.Fatal(err)
	}
	if rows[0].Granularity != 300 || rows[0].ID != "ETH-USD:300:1700000300" {
		t.Fatalf("granularity not inferred: %+v", rows[0])
	}
	passthrough := json.RawMessage(`{"message":"x"}`)
	if string(candleRowsToObjects(passthrough, "X", 60)) != string(passthrough) {
		t.Fatal("non-array payload must pass through")
	}
}

func TestParseLookback(t *testing.T) {
	cases := map[string]time.Duration{"15m": 15 * time.Minute, "2h": 2 * time.Hour, "30d": 30 * 24 * time.Hour, "1w": 7 * 24 * time.Hour}
	for in, want := range cases {
		got, err := parseLookback(in)
		if err != nil || got != want {
			t.Errorf("parseLookback(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "abc", "-3d", "0d", "1e12d", "100000h", "nand", "infd", "+infw"} {
		if _, err := parseLookback(bad); err == nil {
			t.Errorf("parseLookback(%q) should fail", bad)
		}
	}
}

func TestNormalizeProductID(t *testing.T) {
	for in, want := range map[string]string{"btc-usd": "BTC-USD", "eth/usdc": "ETH-USDC", " sol_usd ": "SOL-USD"} {
		if got := normalizeProductID(in); got != want {
			t.Errorf("normalizeProductID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateProductID(t *testing.T) {
	if id, err := validateProductID("btc/usd"); err != nil || id != "BTC-USD" {
		t.Fatalf("got %q, %v", id, err)
	}
	for _, bad := range []string{"BTC-USD?x#", "../time", "BTC", "BTC-USD/book", "BTC%2FUSD", ""} {
		if _, err := validateProductID(bad); err == nil {
			t.Errorf("validateProductID(%q) should fail", bad)
		}
	}
}

func TestInferGranularitySkipsGaps(t *testing.T) {
	rows := []candle{{Time: 1500}, {Time: 900}, {Time: 600}, {Time: 300}}
	if g := inferGranularity(rows); g != 300 {
		t.Fatalf("inferGranularity = %d, want 300", g)
	}
	if g := inferGranularity([]candle{{Time: 70}, {Time: 0}}); g != 0 {
		t.Fatalf("unsupported spacing should give 0, got %d", g)
	}
}

func statsEntry(open, last, vol string) productStats {
	var s productStats
	s.Stats24h.Open, s.Stats24h.Last, s.Stats24h.Volume = open, last, vol
	return s
}

func TestRankMovers(t *testing.T) {
	stats := map[string]productStats{
		"AAA-USD": statsEntry("10", "12", "1000"),  // +20%, notional 12000
		"BBB-USD": statsEntry("10", "8", "100000"), // -20%, notional 800000
		"CCC-EUR": statsEntry("10", "15", "10"),    // other quote
		"DDD-USD": statsEntry("10", "11", "5"),     // tiny notional
		"OFF-USD": statsEntry("10", "30", "1000"),  // disabled
	}
	products := []productMeta{
		{ID: "AAA-USD", BaseCurrency: "AAA", QuoteCurrency: "USD", Status: "online"},
		{ID: "BBB-USD", BaseCurrency: "BBB", QuoteCurrency: "USD", Status: "online"},
		{ID: "CCC-EUR", BaseCurrency: "CCC", QuoteCurrency: "EUR", Status: "online"},
		{ID: "DDD-USD", BaseCurrency: "DDD", QuoteCurrency: "USD", Status: "online"},
		{ID: "OFF-USD", BaseCurrency: "OFF", QuoteCurrency: "USD", Status: "delisted", TradingDisabled: true},
	}
	rows := rankMovers(stats, products, "usd", "change", 100, false, false, 10)
	if len(rows) != 2 || rows[0].ProductID != "AAA-USD" || rows[1].ProductID != "BBB-USD" {
		t.Fatalf("unexpected ranking: %+v", rows)
	}
	if rows[0].ChangePct != 20 || rows[0].VolumeQuote != 12000 {
		t.Fatalf("bad math: %+v", rows[0])
	}
	byVol := rankMovers(stats, products, "USD", "volume", 0, false, false, 1)
	if len(byVol) != 1 || byVol[0].ProductID != "BBB-USD" {
		t.Fatalf("volume ranking wrong: %+v", byVol)
	}
	none := rankMovers(stats, products, "JPY", "change", 0, false, false, 10)
	if len(none) != 0 {
		t.Fatalf("expected no JPY rows, got %+v", none)
	}
	withDisabled := rankMovers(stats, products, "USD", "change", 0, false, true, 1)
	if withDisabled[0].ProductID != "OFF-USD" {
		t.Fatalf("include-disabled should surface OFF-USD first: %+v", withDisabled)
	}
}

func TestDepthMath(t *testing.T) {
	bids := []bookLevel{{Price: 99, Size: 1}, {Price: 98, Size: 2}, {Price: 90, Size: 10}}
	asks := []bookLevel{{Price: 101, Size: 1}, {Price: 102, Size: 1}}
	mid := 100.0
	bands := computeBands(bids, asks, mid, []float64{1, 2})
	if bands[0].BidBase != 1 || bands[0].AskBase != 1 {
		t.Fatalf("1%% band wrong: %+v", bands[0])
	}
	if bands[1].BidBase != 3 || bands[1].AskBase != 2 {
		t.Fatalf("2%% band wrong: %+v", bands[1])
	}
	buy := walkBook(asks, 152, mid, "buy")
	if !buy.FullyFilled || buy.LevelsUsed != 2 {
		t.Fatalf("buy walk wrong: %+v", buy)
	}
	wantAvg := 152 / (1 + 51.0/102)
	if math.Abs(buy.AvgPrice-wantAvg) > 1e-6 || buy.SlippageBps <= 0 {
		t.Fatalf("avg price %v want %v (slip %v)", buy.AvgPrice, wantAvg, buy.SlippageBps)
	}
	tooBig := walkBook(asks, 1e9, mid, "buy")
	if tooBig.FullyFilled {
		t.Fatal("order larger than book must report fully_filled=false")
	}
	if s := spreadBps(99, 101); math.Abs(s-200) > 1e-9 {
		t.Fatalf("spread bps = %v, want 200", s)
	}
	for _, bad := range []string{"0.5,x", "NaN", "Inf", "-1"} {
		if _, err := parsePctList(bad); err == nil {
			t.Fatalf("bad pct list %q should fail", bad)
		}
	}
}

func TestAggregateFlow(t *testing.T) {
	now := time.Now().UTC()
	ts := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339Nano) }
	trades := []exchangeTrade{
		{TradeID: 3, Side: "sell", Size: "2", Price: "100", Time: ts(time.Minute)},     // taker buy
		{TradeID: 2, Side: "buy", Size: "1", Price: "110", Time: ts(2 * time.Minute)},  // taker sell
		{TradeID: 1, Side: "sell", Size: "5", Price: "90", Time: ts(30 * time.Minute)}, // outside window
	}
	v := aggregateFlow(trades, now.Add(-10*time.Minute), 1)
	if v.Trades != 2 || v.TakerBuyBase != 2 || v.TakerSellBase != 1 || v.NetBase != 1 {
		t.Fatalf("flow totals wrong: %+v", v)
	}
	if math.Abs(v.VWAP-310.0/3) > 1e-6 {
		t.Fatalf("vwap = %v", v.VWAP)
	}
	if len(v.Largest) != 1 || v.Largest[0].TradeID != 3 || v.Largest[0].TakerSide != "buy" {
		t.Fatalf("largest print wrong: %+v", v.Largest)
	}
	empty := aggregateFlow(nil, now, 5)
	if empty.Trades != 0 || empty.Largest == nil {
		t.Fatalf("empty flow should have zero trades and non-nil largest: %+v", empty)
	}
}

func TestCompareStats(t *testing.T) {
	cs := []candle{{Time: 0, Close: 100}, {Time: 86400, Close: 120}, {Time: 172800, Close: 90}, {Time: 259200, Close: 110}}
	r := summarizeCandles("BTC-USD", cs, 86400, 0, 259200)
	if r.ReturnPct == nil || *r.ReturnPct != 10 || *r.MaxDrawdownPct != 25 || *r.AnnualVolPct <= 0 {
		t.Fatalf("summary wrong: %+v", r)
	}
	if r.MissingBuckets != 0 || r.CoveragePct == nil || *r.CoveragePct != 100 || r.Sparse {
		t.Fatalf("full window coverage wrong: %+v", r)
	}
	if short := summarizeCandles("X", cs[:1], 86400, 0, 259200); short.Note == "" || short.ReturnPct != nil || short.MissingBuckets != 3 || !short.Sparse {
		t.Fatalf("single candle should carry backfill note, missing count and null metrics: %+v", short)
	}
	a := logReturns(cs, 86400)
	if corr, n := correlation(a, a); n != 3 || math.Abs(corr-1) > 1e-9 {
		t.Fatalf("self correlation = %v over %d", corr, n)
	}
	if got := countGaps([]int64{0, 3600, 14400}, 3600); got != 2 {
		t.Fatalf("countGaps = %d, want 2", got)
	}
}

func TestBackfillWindows(t *testing.T) {
	start := time.Unix(0, 0).UTC()
	end := start.Add(700 * time.Hour)
	w := backfillWindows(start, end, 3600)
	if len(w) != 3 || !w[0][1].Equal(start.Add(299*time.Hour)) || !w[2][1].Equal(end) {
		t.Fatalf("windows wrong: %v", w)
	}
	exact := backfillWindows(start, start.Add(598*time.Hour), 3600)
	if len(exact) != 2 {
		t.Fatalf("exact multiple of step should yield 2 windows, got %d: %v", len(exact), exact)
	}
	for _, win := range exact {
		if buckets := int(win[1].Sub(win[0]).Hours()) + 1; buckets > 300 {
			t.Fatalf("window %v spans %d buckets inclusive, over the 300 limit", win, buckets)
		}
	}
	same := backfillWindows(end, end, 3600)
	if len(same) != 1 || !same[0][0].Equal(end) || !same[0][1].Equal(end) {
		t.Fatalf("equal start/end must return one window to refresh the open bucket, got %v", same)
	}
	if len(backfillWindows(end, start, 3600)) != 0 {
		t.Fatal("inverted range must yield no windows")
	}
}

func TestDiffListings(t *testing.T) {
	prev := map[string]productMeta{
		"AAA-USD": {ID: "AAA-USD", Status: "online"},
		"OLD-USD": {ID: "OLD-USD", Status: "online"},
	}
	cur := map[string]productMeta{
		"AAA-USD": {ID: "AAA-USD", Status: "online", CancelOnly: true},
		"NEW-USD": {ID: "NEW-USD", Status: "online"},
	}
	added, removed, changed := diffListings(prev, cur)
	if len(added) != 1 || added[0] != "NEW-USD" || len(removed) != 1 || removed[0] != "OLD-USD" {
		t.Fatalf("added=%v removed=%v", added, removed)
	}
	if len(changed) != 1 || changed[0].Field != "cancel_only" || changed[0].To != "true" {
		t.Fatalf("changed=%+v", changed)
	}
	a2, r2, c2 := diffListings(cur, cur)
	if len(a2)+len(r2)+len(c2) != 0 {
		t.Fatal("identical catalogs must produce no diff")
	}
}

func TestCompareSkipsReturnsAcrossMissingBuckets(t *testing.T) {
	day := int64(86400)
	// Monday, Tuesday missing, Wednesday, Thursday, Friday.
	cs := []candle{{Time: 0, Close: 100}, {Time: 2 * day, Close: 150}, {Time: 3 * day, Close: 151}, {Time: 4 * day, Close: 152}}
	rets := logReturns(cs, int(day))
	if _, ok := rets[2*day]; ok {
		t.Fatal("Monday-to-Wednesday move must not count as a one-day return")
	}
	if len(rets) != 2 {
		t.Fatalf("want 2 adjacent returns, got %d", len(rets))
	}
	r := summarizeCandles("BTC-USD", cs, int(day), 0, 4*day)
	if r.MissingBuckets != 1 || r.CoveragePct == nil || *r.CoveragePct != 80 {
		t.Fatalf("gap accounting wrong: missing=%d cov=%v", r.MissingBuckets, r.CoveragePct)
	}
	if r.Sparse || r.AnnualVolPct == nil || *r.AnnualVolPct > 50 {
		t.Fatalf("vol should use only adjacent returns: %+v", r)
	}
	sparse := summarizeCandles("X", []candle{{Time: 0, Close: 1}, {Time: 5 * day, Close: 2}, {Time: 6 * day, Close: 2.1}}, int(day), 0, 6*day)
	if !sparse.Sparse || sparse.AnnualVolPct != nil || sparse.Note == "" {
		t.Fatalf("sparse coverage must withhold risk stats: %+v", sparse)
	}
	// Seven consecutive days inside a 90-day requested window must NOT report 100% coverage.
	sevenDays := make([]candle, 7)
	for i := range sevenDays {
		sevenDays[i] = candle{Time: int64(83+i) * day, Close: 100 + float64(i)}
	}
	shortHist := summarizeCandles("BTC-USD", sevenDays, int(day), 0, 89*day)
	if shortHist.MissingBuckets != 83 || shortHist.CoveragePct == nil || *shortHist.CoveragePct >= 10 {
		t.Fatalf("leading edge gaps not counted: missing=%d cov=%v", shortHist.MissingBuckets, shortHist.CoveragePct)
	}
	if !shortHist.Sparse || shortHist.AnnualVolPct != nil || shortHist.Note == "" {
		t.Fatalf("7d history inside 90d window must be sparse and withhold vol: %+v", shortHist)
	}
	// Trailing edge gaps must also count against coverage.
	earlyOnly := make([]candle, 7)
	for i := range earlyOnly {
		earlyOnly[i] = candle{Time: int64(i) * day, Close: 100 + float64(i)}
	}
	staleHist := summarizeCandles("ETH-USD", earlyOnly, int(day), 0, 89*day)
	if staleHist.MissingBuckets != 83 || !staleHist.Sparse || staleHist.AnnualVolPct != nil {
		t.Fatalf("trailing edge gaps not counted: %+v", staleHist)
	}
}
