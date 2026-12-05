// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"github.com/spf13/cobra"
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

func mkPair(addr, base, baseSym, quoteSym, price string, liq, vol float64, buys, sells int, ageHours float64) dexPair {
	return dexPair{
		ChainID: "solana", DexID: "raydium", PairAddress: addr,
		BaseToken:     dexToken{Address: base, Symbol: baseSym},
		QuoteToken:    dexToken{Address: "Q-" + quoteSym, Symbol: quoteSym},
		PriceUSD:      price,
		PriceNative:   "2",
		Liquidity:     &dexLiquidity{USD: liq},
		Volume:        map[string]float64{"h24": vol},
		PriceChange:   map[string]float64{"h1": 1, "h24": 5},
		Txns:          map[string]dexTxnCount{"h24": {Buys: buys, Sells: sells}},
		PairCreatedAt: testNow.Add(-time.Duration(ageHours * float64(time.Hour))).UnixMilli(),
	}
}

func TestDecodeDexPairsShapes(t *testing.T) {
	cases := map[string]int{
		`[{"pairAddress":"a"},{"pairAddress":"b"}]`:           2,
		`{"schemaVersion":"1","pairs":[{"pairAddress":"a"}]}`: 1,
		`{"pair":{"pairAddress":"a"},"pairs":null}`:           1,
		`null`: 0,
	}
	for in, want := range cases {
		got, err := decodeDexPairs(json.RawMessage(in))
		if err != nil || len(got) != want {
			t.Fatalf("decodeDexPairs(%s) = %d, %v; want %d", in, len(got), err, want)
		}
	}
}

func TestBuildBestPoolRanksAndSpreads(t *testing.T) {
	pairs := []dexPair{
		mkPair("p1", "TOK", "JUP", "SOL", "1.00", 50000, 1000, 10, 5, 100),
		mkPair("p2", "TOK", "JUP", "USDC", "1.10", 900000, 5000, 10, 5, 100),
		mkPair("p3", "TOK", "JUP", "USDC", "0.90", 100, 10, 1, 1, 100),
	}
	v := buildBestPool(pairs, "solana", "TOK", "", 1000, 10, testNow)
	if v.Best == nil || v.Best.PairAddress != "p2" {
		t.Fatalf("best = %+v, want p2", v.Best)
	}
	if v.QualifyingPool != 2 {
		t.Fatalf("qualifying = %d, want 2 (dust pool excluded)", v.QualifyingPool)
	}
	// (1.10 - 1.00) / 1.10 * 100 = 9.09
	if v.PriceSpreadPct != 9.09 {
		t.Fatalf("spread = %v, want 9.09", v.PriceSpreadPct)
	}
	q := buildBestPool(pairs, "solana", "TOK", "SOL", 0, 10, testNow)
	if q.Best == nil || q.Best.PairAddress != "p1" {
		t.Fatalf("quote filter best = %+v, want p1", q.Best)
	}
	empty := buildBestPool(pairs, "solana", "TOK", "", 1e9, 10, testNow)
	if empty.Best != nil || empty.Note == "" {
		t.Fatalf("expected empty view with note, got %+v", empty)
	}
}

func TestBuildPriceBoardPicksDeepestAndReportsMissing(t *testing.T) {
	pairs := []dexPair{
		mkPair("p1", "A", "AAA", "SOL", "2.00", 1000, 0, 0, 0, 1),
		mkPair("p2", "A", "AAA", "USDC", "2.10", 9000, 0, 0, 0, 1),
		mkPair("p3", "B", "BBB", "SOL", "4.00", 500, 0, 0, 0, 1),
	}
	v := buildPriceBoard(pairs, "solana", []string{"A", "B", "C", "D"}, map[string]bool{"d": true}, testNow)
	if len(v.Prices) != 2 || v.Prices[0].PairAddress != "p2" || v.Prices[0].PriceUSD != 2.10 {
		t.Fatalf("prices = %+v", v.Prices)
	}
	if len(v.NotFound) != 1 || v.NotFound[0] != "C" {
		t.Fatalf("not found = %v", v.NotFound)
	}
	if len(v.LookupFailed) != 1 || v.LookupFailed[0] != "D" {
		t.Fatalf("lookup failed = %v, want [D]", v.LookupFailed)
	}
	// Token only seen as the quote side: USD price = base USD / native price.
	qv := buildPriceBoard(pairs, "solana", []string{"Q-SOL"}, nil, testNow)
	if len(qv.Prices) != 1 || qv.Prices[0].PriceUSD != 1.0 {
		t.Fatalf("quote-side price = %+v, want 1.0", qv.Prices)
	}
}

func TestApplyScreenFiltersAndSorts(t *testing.T) {
	pairs := []dexPair{
		mkPair("old", "A", "A", "SOL", "1", 200000, 10, 10, 10, 500),
		mkPair("new", "B", "B", "SOL", "1", 150000, 900, 30, 10, 2),
		mkPair("thin", "C", "C", "SOL", "1", 50, 5000, 1, 1, 1),
	}
	rows := applyScreen(pairs, screenFilter{MinLiquidity: 1000, Sort: "volume"}, testNow)
	if len(rows) != 2 || rows[0].PairAddress != "new" || rows[0].AgeHours == nil {
		t.Fatalf("rows = %+v", rows)
	}
	rows = applyScreen(pairs, screenFilter{MaxAge: 24 * time.Hour, MinBuyRatio: 0.6, Sort: "liquidity"}, testNow)
	if len(rows) != 1 || rows[0].PairAddress != "new" {
		t.Fatalf("age/buy-ratio rows = %+v", rows)
	}
}

func TestMergeFeedItemsDedupes(t *testing.T) {
	var order []string
	by := map[string]*freshCandidate{}
	mergeFeedItems(&order, by, []freshFeedItem{{ChainID: "solana", TokenAddress: "X", TotalAmount: 50}, {ChainID: "base", TokenAddress: "Y"}}, "boosted", "")
	mergeFeedItems(&order, by, []freshFeedItem{{ChainID: "solana", TokenAddress: "x"}}, "profile", "")
	if len(order) != 2 {
		t.Fatalf("order = %v", order)
	}
	c := by["solana|x"]
	if c == nil || len(c.Reasons) != 2 || c.BoostTotal != 50 {
		t.Fatalf("candidate = %+v", c)
	}
	var o2 []string
	mergeFeedItems(&o2, map[string]*freshCandidate{}, []freshFeedItem{{ChainID: "solana", TokenAddress: "X"}, {ChainID: "base", TokenAddress: "Y"}}, "ad", "base")
	if len(o2) != 1 {
		t.Fatalf("chain filter order = %v", o2)
	}
}

func TestBuildVetFlags(t *testing.T) {
	young := mkPair("p1", "TOK", "NEW", "SOL", "1", 4000, 10, 5, 20, 3)
	orders := []vetOrder{
		{Type: "tokenAd", Status: "approved", PaymentTimestamp: testNow.Add(-2 * time.Hour).UnixMilli()},
		{Type: "communityTakeover", Status: "approved", PaymentTimestamp: testNow.Add(-100 * time.Hour).UnixMilli()},
	}
	v := buildVet([]dexPair{young}, orders, "solana", "TOK", testNow)
	want := []string{"liquidity_under_10k", "pair_age_under_24h", "sells_exceed_buys_2x", "no_socials", "cto", "paid_ad_last_24h"}
	for _, f := range want {
		if !containsString(v.Flags, f) {
			t.Fatalf("flags %v missing %q", v.Flags, f)
		}
	}
	if v.Symbol != "NEW" || v.PoolCount != 1 {
		t.Fatalf("vet = %+v", v)
	}
	none := buildVet(nil, nil, "solana", "TOK", testNow)
	if len(none.Flags) != 1 || none.Flags[0] != "no_pools" {
		t.Fatalf("empty flags = %v", none.Flags)
	}
}

func TestDiffSnapshots(t *testing.T) {
	prev := pairSnapshot{PriceUSD: 2, LiquidityUSD: 1000, VolumeH24: 100, TakenAt: "t0"}
	cur := pairSnapshot{PriceUSD: 3, LiquidityUSD: 500, VolumeH24: 150}
	d := diffSnapshots(prev, cur)
	if d.PriceChangePct != 50 || d.LiquidityChgPct != -50 || d.VolumeH24Delta != 50 || d.PreviousAt != "t0" {
		t.Fatalf("diff = %+v", d)
	}
	if pctChange(0, 5) != 0 {
		t.Fatal("pctChange from zero should be 0")
	}
}

func TestSplitAddressesDedupes(t *testing.T) {
	got := splitAddresses("a,b", "A c", "\n")
	if len(got) != 3 {
		t.Fatalf("got %v", got)
	}
}

func TestIsAdOrder(t *testing.T) {
	cases := map[vetOrder]bool{
		{Type: "tokenAd", Status: "approved"}:           true,
		{Type: "trendingBarAd", Status: "processing"}:   true,
		{Type: "tokenAd", Status: "rejected"}:           false,
		{Type: "tokenAd", Status: "cancelled"}:          false,
		{Type: "communityTakeover", Status: "approved"}: false,
	}
	for o, want := range cases {
		if got := isAdOrder(o); got != want {
			t.Fatalf("isAdOrder(%+v) = %v, want %v", o, got, want)
		}
	}
}

func TestTokenSideQuoteAndFailedSet(t *testing.T) {
	p := mkPair("p", "A", "AAA", "SOL", "4.00", 1, 0, 0, 0, 1)
	if sym, price := tokenSideQuote(p, "a"); sym != "AAA" || price != 4 {
		t.Fatalf("base side = %s %v", sym, price)
	}
	if sym, price := tokenSideQuote(p, "Q-SOL"); sym != "SOL" || price != 2 {
		t.Fatalf("quote side = %s %v, want SOL 2", sym, price)
	}
	set := failedTokenSet([]dexFetchFailure{{Tokens: []string{"AbC", "x"}}})
	if !set["abc"] || !set["x"] || len(set) != 2 {
		t.Fatalf("failed set = %v", set)
	}
}

func TestBuildVetOldestAgeOptional(t *testing.T) {
	none := buildVet(nil, nil, "solana", "TOK", testNow)
	if none.OldestPairAgeHrs != nil {
		t.Fatalf("oldest age = %v, want nil", *none.OldestPairAgeHrs)
	}
	v := buildVet([]dexPair{mkPair("p1", "TOK", "T", "SOL", "1", 1, 0, 0, 0, 30)}, nil, "solana", "TOK", testNow)
	if v.OldestPairAgeHrs == nil || *v.OldestPairAgeHrs != 30 {
		t.Fatalf("oldest age = %v", v.OldestPairAgeHrs)
	}
}

func TestQuoteSideBuyRatio(t *testing.T) {
	r := 0.75
	if br := quoteSideBuyRatio(dexPairRow{BuyRatioH24: &r}); br == nil || *br != 0.25 {
		t.Fatalf("quoteSideBuyRatio = %v, want 0.25", br)
	}
	if quoteSideBuyRatio(dexPairRow{}) != nil {
		t.Fatal("unknown buy ratio must stay nil")
	}
}

// A base token rising 100% against its quote says nothing about the quote
// token's USD move, so quote-side rows must not report a derived change.
func TestQuoteSideRowsHaveNoDerivedChange(t *testing.T) {
	p := mkPair("p", "SOLX", "SOL", "USDC", "200", 5000, 0, 10, 10, 1)
	p.QuoteToken.Address = "USDC"
	p.PriceChange = map[string]float64{"h1": 100, "h24": 100}
	row := tokenViewRow(p, "USDC", testNow)
	if row.ChangeH1 != nil || row.ChangeH24 != nil || row.Note != quoteSideChangeNote {
		t.Fatalf("quote-side row change = %v/%v note %q; want null with note", row.ChangeH1, row.ChangeH24, row.Note)
	}
	base := tokenViewRow(p, "SOLX", testNow)
	if base.ChangeH24 == nil || *base.ChangeH24 != 100 || base.Note != "" {
		t.Fatalf("base-side row change = %v note %q; want 100 and no note", base.ChangeH24, base.Note)
	}
	pv := buildPriceBoard([]dexPair{p}, "solana", []string{"USDC"}, nil, testNow)
	if len(pv.Prices) != 1 || pv.Prices[0].ChangeH24 != nil || pv.Prices[0].Note != quoteSideChangeNote {
		t.Fatalf("price board quote-side row = %+v", pv.Prices)
	}
}

func TestFlagSuspectRowsDemotesCopycats(t *testing.T) {
	rows := []dexPairRow{
		{BaseSymbol: "PEPE", PriceUSD: 1.0, LiquidityUSD: 49_000_000, VolumeH24: 0.86, PairAddress: "fake"},
		{BaseSymbol: "PEPE", PriceUSD: 1.0, LiquidityUSD: 20_000_000, VolumeH24: 5_000_000, PairAddress: "real"},
		{BaseSymbol: "PEPE", PriceUSD: 1.05, LiquidityUSD: 1_000_000, VolumeH24: 200_000, PairAddress: "real2"},
		{BaseSymbol: "PEPE", PriceUSD: 1.6, LiquidityUSD: 900_000, VolumeH24: 300_000, PairAddress: "outlier"},
	}
	flagSuspectRows(rows)
	if len(rows[0].Suspect) != 1 || rows[0].Suspect[0] != "untraded-liquidity" {
		t.Fatalf("fake pair flags = %v", rows[0].Suspect)
	}
	if len(rows[1].Suspect) != 0 || len(rows[2].Suspect) != 0 {
		t.Fatalf("clean pairs flagged: %v %v", rows[1].Suspect, rows[2].Suspect)
	}
	if len(rows[3].Suspect) != 1 || rows[3].Suspect[0] != "price-outlier" {
		t.Fatalf("outlier flags = %v", rows[3].Suspect)
	}
}

func TestPoolsTruncatedAtAPILimit(t *testing.T) {
	pairs := make([]dexPair, dexPairsPerTokenLimit)
	if v := buildVet(pairs, nil, "solana", "x", time.Now()); !v.PoolsTruncated {
		t.Fatal("vet should mark a full 30-pair response as truncated")
	}
	if v := buildVet(pairs[:3], nil, "solana", "x", time.Now()); v.PoolsTruncated {
		t.Fatal("vet should not mark a short response as truncated")
	}
}

func TestSearchExtractsPairsEnvelope(t *testing.T) {
	raw := json.RawMessage(`{"schemaVersion":"1.0.0","pairs":[{"pairAddress":"a"},{"pairAddress":"b"}]}`)
	got := extractSearchResults(raw, dexSearchResponsePaths...)
	if len(got) != 2 {
		t.Fatalf("search results = %d, want 2 pairs (not the wrapper)", len(got))
	}
}

func TestBestPairForTokenComparesBothSides(t *testing.T) {
	base := mkPair("base", "TOK", "TOK", "SOL", "1", 1000, 0, 0, 0, 1)
	quote := mkPair("quote", "OTHER", "OTH", "TOK", "1", 9000, 0, 0, 0, 1)
	quote.QuoteToken.Address = "TOK"
	got, ok := bestPairForToken([]dexPair{base, quote}, "solana", "TOK")
	if !ok || got.PairAddress != "quote" {
		t.Fatalf("best = %s, want the deeper quote-side pool", got.PairAddress)
	}
}

func TestBuildBestPoolQuoteSidePrice(t *testing.T) {
	// OTH/TOK pool: OTH = $4, priceNative 2 TOK per OTH, so TOK = $2.
	p := mkPair("p", "OTHER", "OTH", "TOK", "4.00", 5000, 0, 30, 10, 1)
	p.QuoteToken.Address = "TOK"
	v := buildBestPool([]dexPair{p}, "solana", "TOK", "", 0, 10, testNow)
	if v.Best == nil || v.Best.PriceUSD != 2 || v.Best.TokenSide != "quote" {
		t.Fatalf("best = %+v, want TOK priced at 2 on the quote side", v.Best)
	}
	if v.Best.BuysH24 != 10 || v.Best.SellsH24 != 30 {
		t.Fatalf("buys/sells = %d/%d, want swapped 10/30", v.Best.BuysH24, v.Best.SellsH24)
	}
	if v.Symbol != "TOK" {
		t.Fatalf("symbol = %q", v.Symbol)
	}
}

func TestBuildVetSwapsQuoteSideTrades(t *testing.T) {
	p := mkPair("p", "OTHER", "OTH", "TOK", "4.00", 50000, 0, 30, 10, 100)
	p.QuoteToken.Address = "TOK"
	v := buildVet([]dexPair{p}, nil, "solana", "TOK", testNow)
	if v.BuysH24 != 10 || v.SellsH24 != 30 {
		t.Fatalf("vet buys/sells = %d/%d, want 10/30 (base buys are token sells)", v.BuysH24, v.SellsH24)
	}
}

func TestSnapshotBlockedWhenLocalDataDisabled(t *testing.T) {
	t.Setenv(noLocalDataEnvVar, "1")
	root := &cobra.Command{Use: "dexscreener-pp-cli"}
	flags := &rootFlags{}
	snap := newNovelSnapshotCmd(flags)
	root.AddCommand(snap)
	if err := applyLocalDataEnv(snap, flags); err == nil {
		t.Fatal("snapshot must refuse to write while DEXSCREENER_NO_LOCAL_DATA=1")
	}
	flags.dryRun = true
	if err := applyLocalDataEnv(snap, flags); err != nil {
		t.Fatalf("dry-run snapshot should be allowed: %v", err)
	}
}
