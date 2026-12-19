// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/payments/dexscreener/internal/cliutil/testenv"

	"github.com/spf13/cobra"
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
	v := buildPriceBoard(pairs, "solana", []string{"A", "B", "C", "D"}, map[string]bool{"D": true}, testNow)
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
	// Solana addresses are case-sensitive: "SolX" and "Solx" stay distinct,
	// while exact duplicates merge reasons.
	var order []string
	by := map[string]*freshCandidate{}
	mergeFeedItems(&order, by, []freshFeedItem{{ChainID: "solana", TokenAddress: "SolX", TotalAmount: 50}, {ChainID: "solana", TokenAddress: "Solx"}}, "boosted", "")
	mergeFeedItems(&order, by, []freshFeedItem{{ChainID: "solana", TokenAddress: "SolX"}}, "profile", "")
	if len(order) != 2 {
		t.Fatalf("solana order = %v, want 2 distinct case-sensitive tokens", order)
	}
	c := by["solana|SolX"]
	if c == nil || len(c.Reasons) != 2 || c.BoostTotal != 50 {
		t.Fatalf("candidate = %+v", c)
	}
	if by["solana|Solx"] == nil || len(by["solana|Solx"].Reasons) != 1 {
		t.Fatalf("distinct-case solana candidate = %+v", by["solana|Solx"])
	}

	// EVM 0x hex addresses dedupe case-insensitively.
	var evmOrder []string
	evmBy := map[string]*freshCandidate{}
	mergeFeedItems(&evmOrder, evmBy, []freshFeedItem{{ChainID: "ethereum", TokenAddress: "0xAbCd1234", TotalAmount: 10}}, "boosted", "")
	mergeFeedItems(&evmOrder, evmBy, []freshFeedItem{{ChainID: "ethereum", TokenAddress: "0xabcd1234"}}, "profile", "")
	if len(evmOrder) != 1 || len(evmBy["ethereum|0xabcd1234"].Reasons) != 2 {
		t.Fatalf("evm dedupe failed: order=%v by=%+v", evmOrder, evmBy)
	}

	var o2 []string
	mergeFeedItems(&o2, map[string]*freshCandidate{}, []freshFeedItem{{ChainID: "solana", TokenAddress: "X"}, {ChainID: "base", TokenAddress: "0x1234"}}, "ad", "base")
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
	// Case-sensitive chains (Solana) preserve distinct letter cases.
	sol := splitAddressesForChain("solana", "SolAbC,Soldef", "Solabc SolAbC", "\n")
	if len(sol) != 3 || sol[0] != "SolAbC" || sol[1] != "Soldef" || sol[2] != "Solabc" {
		t.Fatalf("solana split = %v, want [SolAbC Soldef Solabc]", sol)
	}
	// EVM hex addresses dedupe case-insensitively while preserving first spelling.
	eth := splitAddressesForChain("ethereum", "0xAbCd,0x1234", "0xabcd 0x9999", "\n")
	if len(eth) != 3 || eth[0] != "0xAbCd" || eth[1] != "0x1234" || eth[2] != "0x9999" {
		t.Fatalf("ethereum split = %v, want [0xAbCd 0x1234 0x9999]", eth)
	}
	// Default splitAddresses preserves case for non-hex values.
	got := splitAddresses("a,b", "A c", "a", "\n")
	if len(got) != 4 {
		t.Fatalf("got %v, want 4 distinct case-sensitive entries", got)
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
	// Solana: exact case matching prevents colliding distinct Base58 addresses.
	p := mkPair("p", "MintA", "AAA", "SOL", "4.00", 1, 0, 0, 0, 1)
	if sym, price := tokenSideQuote(p, "MintA"); sym != "AAA" || price != 4 {
		t.Fatalf("solana base side = %s %v", sym, price)
	}
	if _, ok := bestPairForToken([]dexPair{p}, "solana", "minta"); ok {
		t.Fatal("solana bestPairForToken must not match different-case address")
	}
	if sym, price := tokenSideQuote(p, "Q-SOL"); sym != "SOL" || price != 2 {
		t.Fatalf("quote side = %s %v, want SOL 2", sym, price)
	}
	solSet := failedTokenSet("solana", []dexFetchFailure{{Tokens: []string{"AbC", "abc"}}})
	if !solSet["AbC"] || !solSet["abc"] || len(solSet) != 2 {
		t.Fatalf("solana failed set = %v, want both cases distinct", solSet)
	}

	// Ethereum: EIP-55 mixed-case hex matches lowercase.
	ep := mkPair("0xPaIr", "0xAbCd1234", "ETHX", "USDC", "4.00", 1, 0, 0, 0, 1)
	ep.ChainID = "ethereum"
	if sym, price := tokenSideQuote(ep, "0xabcd1234"); sym != "ETHX" || price != 4 {
		t.Fatalf("evm base side = %s %v", sym, price)
	}
	if _, ok := bestPairForToken([]dexPair{ep}, "ethereum", "0xabcd1234"); !ok {
		t.Fatal("evm bestPairForToken should match case-insensitively")
	}
	evmSet := failedTokenSet("ethereum", []dexFetchFailure{{Tokens: []string{"0xAbCd", "0xabcd"}}})
	if !evmSet["0xabcd"] || len(evmSet) != 1 {
		t.Fatalf("evm failed set = %v, want single normalized key", evmSet)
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

func runCLIAgainstServer(t *testing.T, handler http.HandlerFunc, args ...string) (string, string, error) {
	t.Helper()
	testenv.Isolate(t)
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	t.Setenv("DEXSCREENER_BASE_URL", srv.URL)
	t.Setenv("DEXSCREENER_DATA_SOURCE", "live")
	cmd := RootCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func unwrapAgentData(t *testing.T, raw string) map[string]any {
	t.Helper()
	var env map[string]any
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatalf("decoding agent output %q: %v", raw, err)
	}
	if results, ok := env["results"].(map[string]any); ok {
		return results
	}
	if data, ok := env["data"].(map[string]any); ok {
		return data
	}
	return env
}

func unwrapAgentRows(t *testing.T, raw string) []map[string]any {
	t.Helper()
	var env struct {
		Results []map[string]any `json:"results"`
		Data    []map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatalf("decoding agent list output %q: %v", raw, err)
	}
	if len(env.Results) > 0 {
		return env.Results
	}
	return env.Data
}

func TestAgentCompactPreservesEndpointMarketFields(t *testing.T) {
	pairJSON := `[{
		"chainId":"solana","dexId":"raydium","url":"https://dexscreener.com/solana/pair1",
		"pairAddress":"PairOne111","baseToken":{"address":"Base1","name":"Jupiter","symbol":"JUP"},
		"quoteToken":{"address":"Quote1","name":"USD Coin","symbol":"USDC"},
		"priceNative":"1.25","priceUsd":"1.25","liquidity":{"usd":500000,"base":200000,"quote":250000},
		"volume":{"h24":120000},"txns":{"h24":{"buys":50,"sells":25}},
		"priceChange":{"h24":4.2},"fdv":1000000,"marketCap":900000,"pairCreatedAt":1700000000000
	}]`
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/tokens/v1/"), strings.HasPrefix(r.URL.Path, "/token-pairs/v1/"):
			_, _ = w.Write([]byte(pairJSON))
		case strings.HasPrefix(r.URL.Path, "/metas/meta/v1/"):
			_, _ = w.Write([]byte(`{"name":"AI","slug":"ai","tokenCount":10,"marketCap":5000000,"liquidity":1000000,"volume":250000,"pairs":` + pairJSON + `}`))
		case r.URL.Path == "/metas/trending/v1":
			_, _ = w.Write([]byte(`[{"name":"AI","slug":"ai","tokenCount":10,"marketCap":5000000,"liquidity":1000000,"volume":250000,"description":"verbose text"}]`))
		case r.URL.Path == "/token-boosts/latest/v1", r.URL.Path == "/token-boosts/top/v1":
			_, _ = w.Write([]byte(`[{"url":"https://dexscreener.com/solana/tok1","chainId":"solana","tokenAddress":"TokBoost1","amount":10,"totalAmount":500,"description":"verbose","links":[{"url":"https://x.com"}]}]`))
		case r.URL.Path == "/community-takeovers/latest/v1":
			_, _ = w.Write([]byte(`[{"url":"https://dexscreener.com/solana/tok2","chainId":"solana","tokenAddress":"TokCTO1","claimDate":"2026-12-05T00:00:00Z","description":"verbose"}]`))
		case r.URL.Path == "/ads/latest/v1":
			_, _ = w.Write([]byte(`[{"url":"https://dexscreener.com/solana/tok3","chainId":"solana","tokenAddress":"TokAd1","date":"2026-12-05T00:00:00Z","type":"tokenAd","durationHours":24,"impressions":10000}]`))
		case strings.HasPrefix(r.URL.Path, "/orders/v1/"):
			_, _ = w.Write([]byte(`{"orders":[{"type":"tokenAd","status":"approved","paymentTimestamp":1733400000000}]}`))
		default:
			http.NotFound(w, r)
		}
	}

	// tokens --agent and token-pairs --agent must retain pair market data.
	for _, cmdArgs := range [][]string{
		{"tokens", "solana", "Base1", "--agent"},
		{"token-pairs", "solana", "Base1", "--agent"},
	} {
		out, stderr, err := runCLIAgainstServer(t, handler, cmdArgs...)
		if err != nil {
			t.Fatalf("%v failed: %v (stderr=%s)", cmdArgs, err, stderr)
		}
		rows := unwrapAgentRows(t, out)
		if len(rows) != 1 {
			t.Fatalf("%v len(results) = %d, want 1\nout=%s", cmdArgs, len(rows), out)
		}
		row := rows[0]
		for _, key := range []string{"pairAddress", "baseToken", "quoteToken", "priceUsd", "liquidity", "volume", "txns"} {
			if _, ok := row[key]; !ok {
				t.Fatalf("%v dropped %q from --agent output: %v", cmdArgs, key, row)
			}
		}
	}

	// metas get --agent must retain nested pair market data.
	out, stderr, err := runCLIAgainstServer(t, handler, "metas", "get", "ai", "--agent")
	if err != nil {
		t.Fatalf("metas get --agent failed: %v (stderr=%s)", err, stderr)
	}
	metaData := unwrapAgentData(t, out)
	metaPairs, ok := metaData["pairs"].([]any)
	if !ok || len(metaPairs) != 1 {
		t.Fatalf("metas get --agent pairs = %v", metaData["pairs"])
	}
	pairRow := metaPairs[0].(map[string]any)
	for _, key := range []string{"pairAddress", "baseToken", "quoteToken", "priceUsd", "liquidity"} {
		if _, ok := pairRow[key]; !ok {
			t.Fatalf("metas get --agent dropped nested pair field %q: %v", key, pairRow)
		}
	}

	// Sibling feeds must retain identifying and market fields while dropping verbose description/links.
	feedCases := []struct {
		args     []string
		wantKeys []string
		dropKeys []string
	}{
		{[]string{"token-boosts", "list-latest", "--agent"}, []string{"chainId", "tokenAddress", "amount", "totalAmount"}, []string{"description", "links"}},
		{[]string{"token-boosts", "list-top", "--agent"}, []string{"chainId", "tokenAddress", "amount", "totalAmount"}, []string{"description", "links"}},
		{[]string{"community-takeovers", "--agent"}, []string{"chainId", "tokenAddress", "claimDate"}, []string{"description"}},
		{[]string{"ads", "--agent"}, []string{"chainId", "tokenAddress", "type", "durationHours", "impressions"}, nil},
		{[]string{"metas", "list-trending", "--agent"}, []string{"name", "slug", "tokenCount", "marketCap", "liquidity", "volume"}, []string{"description"}},
	}
	for _, tc := range feedCases {
		out, stderr, err := runCLIAgainstServer(t, handler, tc.args...)
		if err != nil {
			t.Fatalf("%v failed: %v (stderr=%s)", tc.args, err, stderr)
		}
		rows := unwrapAgentRows(t, out)
		if len(rows) != 1 {
			t.Fatalf("%v unexpected output: len=%d out=%s", tc.args, len(rows), out)
		}
		for _, k := range tc.wantKeys {
			if _, ok := rows[0][k]; !ok {
				t.Fatalf("%v dropped %q: %v", tc.args, k, rows[0])
			}
		}
		for _, k := range tc.dropKeys {
			if _, ok := rows[0][k]; ok {
				t.Fatalf("%v should have stripped verbose %q in compact mode: %v", tc.args, k, rows[0])
			}
		}
	}

	// orders --agent must preserve paymentTimestamp on wrapped orders.
	out, stderr, err = runCLIAgainstServer(t, handler, "orders", "solana", "Base1", "--agent")
	if err != nil {
		t.Fatalf("orders --agent failed: %v (stderr=%s)", err, stderr)
	}
	ordersData := unwrapAgentData(t, out)
	ordersList, ok := ordersData["orders"].([]any)
	if !ok || len(ordersList) != 1 {
		t.Fatalf("orders --agent missing orders: %v", ordersData)
	}
	if _, ok := ordersList[0].(map[string]any)["paymentTimestamp"]; !ok {
		t.Fatalf("orders --agent dropped paymentTimestamp: %v", ordersList[0])
	}
}

func TestSnapshotMixedDiffAndSolanaCasePreservedInAgentMode(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "snap.db")
	prices := map[string]string{
		"PairAbc1": "1.00",
		"Pairabc1": "2.00",
		"Pair3":    "3.00",
		"Pair4":    "4.00",
		"Pair5":    "5.00",
	}
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/latest/dex/pairs/solana/"), ",")
		var pairs []dexPair
		for _, addr := range parts {
			if px, ok := prices[addr]; ok {
				pairs = append(pairs, mkPair(addr, "Base-"+addr, "SYM", "USDC", px, 50000, 10000, 10, 5, 48))
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"pairs": pairs})
	}

	// First run: record only PairAbc1 so only 1 of 5 pairs has a prior snapshot.
	if _, stderr, err := runCLIAgainstServer(t, handler, "snapshot", "solana", "PairAbc1", "--db", dbPath, "--agent"); err != nil {
		t.Fatalf("seed snapshot failed: %v (stderr=%s)", err, stderr)
	}
	time.Sleep(5 * time.Millisecond)
	prices["PairAbc1"] = "1.50"

	// Second run: snapshot all 5 pairs (including case-distinct Solana pair Pairabc1) with --diff --agent.
	out, stderr, err := runCLIAgainstServer(t, handler, "snapshot", "solana", "PairAbc1,Pairabc1,Pair3,Pair4,Pair5", "--diff", "--db", dbPath, "--agent")
	if err != nil {
		t.Fatalf("mixed snapshot --diff --agent failed: %v (stderr=%s)", err, stderr)
	}
	data := unwrapAgentData(t, out)
	snaps, ok := data["snapshots"].([]any)
	if !ok || len(snaps) != 5 {
		t.Fatalf("expected 5 distinct Solana snapshots (including PairAbc1 & Pairabc1), got %d: %s", len(snaps), out)
	}
	first := snaps[0].(map[string]any)
	diffObj, ok := first["diff"].(map[string]any)
	if !ok {
		t.Fatalf("minority diff field was stripped from snapshot --diff --agent row: %v", first)
	}
	if diffObj["priceChangePct"] != float64(50) {
		t.Fatalf("expected priceChangePct=50, got %v", diffObj["priceChangePct"])
	}
	second := snaps[1].(map[string]any)
	if second["pairAddress"] != "Pairabc1" || second["priceUsd"] != float64(2) {
		t.Fatalf("case-distinct Solana pair collided: %v", second)
	}
	if _, hasDiff := second["diff"]; hasDiff {
		t.Fatalf("Pairabc1 had no prior snapshot and should not inherit PairAbc1's diff: %v", second)
	}
}

func TestScreenMixedSuspectPreservedInAgentMode(t *testing.T) {
	pairs := []dexPair{
		mkPair("p1", "B1", "REAL", "USDC", "1.00", 200000, 50000, 100, 80, 72),
		mkPair("p2", "B2", "REAL", "USDC", "1.01", 180000, 40000, 90, 70, 72),
		mkPair("p3", "B3", "REAL", "USDC", "0.99", 160000, 30000, 80, 60, 72),
		mkPair("p4", "B4", "REAL", "USDC", "1.02", 140000, 20000, 70, 50, 72),
		// 1 of 5 pairs has untraded liquidity => suspect minority row.
		mkPair("fake", "B5", "REAL", "USDC", "1.00", 500000, 0.50, 0, 0, 72),
	}
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"pairs": pairs})
	}
	out, stderr, err := runCLIAgainstServer(t, handler, "screen", "REAL", "--agent")
	if err != nil {
		t.Fatalf("screen --agent failed: %v (stderr=%s)", err, stderr)
	}
	data := unwrapAgentData(t, out)
	rows, ok := data["pairs"].([]any)
	if !ok || len(rows) != 5 {
		t.Fatalf("expected 5 rows, got %v", data["pairs"])
	}
	foundSuspect := false
	for _, raw := range rows {
		m := raw.(map[string]any)
		if m["pairAddress"] == "fake" {
			if susp, ok := m["suspect"].([]any); ok && len(susp) > 0 {
				foundSuspect = true
			}
		}
	}
	if !foundSuspect {
		t.Fatalf("minority suspect warning was stripped in screen --agent output: %s", out)
	}
}

func TestBestPoolMixedQuoteSidePreservedInAgentMode(t *testing.T) {
	quotePool := mkPair("p5-quote", "OTHER", "OTH", "TOK", "4.00", 10000, 5000, 30, 10, 48)
	quotePool.QuoteToken.Address = "TOK"
	pairs := []dexPair{
		mkPair("p1", "TOK", "TOK", "USDC", "2.00", 500000, 50000, 50, 40, 48),
		mkPair("p2", "TOK", "TOK", "SOL", "2.02", 400000, 40000, 40, 30, 48),
		mkPair("p3", "TOK", "TOK", "USDT", "1.99", 300000, 30000, 30, 20, 48),
		mkPair("p4", "TOK", "TOK", "JUP", "2.01", 200000, 20000, 20, 10, 48),
		quotePool,
	}
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(pairs)
	}
	out, stderr, err := runCLIAgainstServer(t, handler, "best-pool", "solana", "TOK", "--agent")
	if err != nil {
		t.Fatalf("best-pool --agent failed: %v (stderr=%s)", err, stderr)
	}
	data := unwrapAgentData(t, out)
	pools, ok := data["pools"].([]any)
	if !ok || len(pools) != 5 {
		t.Fatalf("expected 5 pools, got %v", data["pools"])
	}
	var quoteRow map[string]any
	for _, raw := range pools {
		m := raw.(map[string]any)
		if m["pairAddress"] == "p5-quote" {
			quoteRow = m
		}
	}
	if quoteRow == nil || quoteRow["tokenSide"] != "quote" || quoteRow["note"] != quoteSideChangeNote {
		t.Fatalf("minority quote-side tokenSide/note was stripped in best-pool --agent: %v", quoteRow)
	}
}

func TestPriceAndFreshMixedQuoteSidePreservedInAgentMode(t *testing.T) {
	qPair := mkPair("pq", "OTHER", "OTH", "TOK5", "4.00", 100000, 20000, 10, 5, 10)
	qPair.QuoteToken.Address = "TOK5"
	allPairs := map[string][]dexPair{
		"TOK1": {mkPair("p1", "TOK1", "T1", "USDC", "1.00", 500000, 50000, 10, 5, 10)},
		"TOK2": {mkPair("p2", "TOK2", "T2", "USDC", "2.00", 400000, 40000, 10, 5, 10)},
		"TOK3": {mkPair("p3", "TOK3", "T3", "USDC", "3.00", 300000, 30000, 10, 5, 10)},
		"TOK4": {mkPair("p4", "TOK4", "T4", "USDC", "4.00", 200000, 20000, 10, 5, 10)},
		"TOK5": {qPair},
	}
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/token-pairs/v1/solana/"):
			tok := strings.TrimPrefix(r.URL.Path, "/token-pairs/v1/solana/")
			_ = json.NewEncoder(w).Encode(allPairs[tok])
		case strings.HasPrefix(r.URL.Path, "/tokens/v1/solana/"):
			var batch []dexPair
			for _, tok := range strings.Split(strings.TrimPrefix(r.URL.Path, "/tokens/v1/solana/"), ",") {
				batch = append(batch, allPairs[tok]...)
			}
			_ = json.NewEncoder(w).Encode(batch)
		case r.URL.Path == "/token-boosts/latest/v1":
			_ = json.NewEncoder(w).Encode([]freshFeedItem{
				{ChainID: "solana", TokenAddress: "TOK1", TotalAmount: 100},
				{ChainID: "solana", TokenAddress: "TOK2", TotalAmount: 90},
				{ChainID: "solana", TokenAddress: "TOK3", TotalAmount: 80},
				{ChainID: "solana", TokenAddress: "TOK4", TotalAmount: 70},
				{ChainID: "solana", TokenAddress: "TOK5", TotalAmount: 60},
			})
		default:
			_, _ = w.Write([]byte(`[]`))
		}
	}

	out, stderr, err := runCLIAgainstServer(t, handler, "price", "solana", "TOK1,TOK2,TOK3,TOK4,TOK5", "--agent")
	if err != nil {
		t.Fatalf("price --agent failed: %v (stderr=%s)", err, stderr)
	}
	priceData := unwrapAgentData(t, out)
	var foundPriceNote bool
	for _, raw := range priceData["prices"].([]any) {
		m := raw.(map[string]any)
		if m["tokenAddress"] == "TOK5" && m["note"] == quoteSideChangeNote {
			foundPriceNote = true
		}
	}
	if !foundPriceNote {
		t.Fatalf("minority quote-side note was stripped in price --agent: %s", out)
	}

	out, stderr, err = runCLIAgainstServer(t, handler, "fresh", "--source", "boosts", "--agent")
	if err != nil {
		t.Fatalf("fresh --agent failed: %v (stderr=%s)", err, stderr)
	}
	freshData := unwrapAgentData(t, out)
	var foundFreshNote bool
	for _, raw := range freshData["tokens"].([]any) {
		m := raw.(map[string]any)
		if m["tokenAddress"] == "TOK5" && m["note"] == quoteSideChangeNote {
			foundFreshNote = true
		}
	}
	if !foundFreshNote {
		t.Fatalf("minority quote-side note was stripped in fresh --agent: %s", out)
	}
}

func TestVetSellOnlyAndZeroTradesAndCancelledCTO(t *testing.T) {
	// Sell-only (0 buys, 100 sells) must trigger sells_exceed_buys_2x.
	sellOnly := mkPair("p1", "TOK", "SELL", "SOL", "1", 50000, 1000, 0, 100, 100)
	v := buildVet([]dexPair{sellOnly}, nil, "solana", "TOK", testNow)
	if !containsString(v.Flags, "sells_exceed_buys_2x") {
		t.Fatalf("sell-only token (0 buys, 100 sells) missing sells_exceed_buys_2x: %v", v.Flags)
	}

	// Zero-trade (0 buys, 0 sells) must NOT trigger sells_exceed_buys_2x.
	noTrades := mkPair("p2", "TOK", "IDLE", "SOL", "1", 50000, 0, 0, 0, 100)
	vIdle := buildVet([]dexPair{noTrades}, nil, "solana", "TOK", testNow)
	if containsString(vIdle.Flags, "sells_exceed_buys_2x") {
		t.Fatalf("zero-trade token must not trigger sells_exceed_buys_2x: %v", vIdle.Flags)
	}

	// Cancelled communityTakeover order must not trigger cto.
	orders := []vetOrder{{Type: "communityTakeover", Status: "cancelled"}}
	vCTO := buildVet([]dexPair{noTrades}, orders, "solana", "TOK", testNow)
	if containsString(vCTO.Flags, "cto") {
		t.Fatalf("cancelled communityTakeover must not trigger cto: %v", vCTO.Flags)
	}

	// End-to-end vet --agent against fake server preserves minority paidAt on orders and sells_exceed_buys_2x.
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/token-pairs/v1/"):
			_ = json.NewEncoder(w).Encode([]dexPair{sellOnly})
		case strings.HasPrefix(r.URL.Path, "/orders/v1/"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"orders": []vetOrder{
					{Type: "tokenProfile", Status: "approved", PaymentTimestamp: testNow.Add(-1 * time.Hour).UnixMilli()},
					{Type: "tokenAd", Status: "rejected", PaymentTimestamp: 0},
					{Type: "tokenAd", Status: "cancelled", PaymentTimestamp: 0},
					{Type: "communityTakeover", Status: "rejected", PaymentTimestamp: 0},
					{Type: "tokenProfile", Status: "processing", PaymentTimestamp: 0},
				},
			})
		}
	}
	out, stderr, err := runCLIAgainstServer(t, handler, "vet", "solana", "TOK", "--agent")
	if err != nil {
		t.Fatalf("vet --agent failed: %v (stderr=%s)", err, stderr)
	}
	data := unwrapAgentData(t, out)
	ordersArr := data["orders"].([]any)
	if _, ok := ordersArr[0].(map[string]any)["paidAt"]; !ok {
		t.Fatalf("minority paidAt field stripped from vet --agent orders: %v", ordersArr[0])
	}
}

func TestNovelCommandsValidateInputsBeforeDryRun(t *testing.T) {
	testenv.Isolate(t)
	cases := [][]string{
		{"best-pool", "--dry-run"},
		{"vet", "--dry-run"},
		{"price", "--dry-run"},
		{"snapshot", "--dry-run"},
		{"screen", "--dry-run"},
		{"screen", "WETH", "--sort", "bogus", "--dry-run"},
		{"fresh", "--source", "bogus", "--dry-run"},
	}
	for _, args := range cases {
		cmd := RootCmd()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err == nil {
			t.Fatalf("%v succeeded under --dry-run despite invalid/missing input; output=%s", args, out.String())
		}
	}
}
