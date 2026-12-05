// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written shared helpers for the DEX Screener novel commands.

package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/payments/dexscreener/internal/client"
)

// dexTokensBatchLimit is the documented maximum number of comma-separated
// token addresses accepted by /tokens/v1/{chainId}/{tokenAddresses}.
const dexTokensBatchLimit = 30

// dexPairsPerTokenLimit is the most pairs /token-pairs/v1 returns for one token.
// A response of exactly this size usually means more pools exist upstream.
const dexPairsPerTokenLimit = 30

// dexPairCompactKeep are pair fields that --agent/--compact must retain on
// pair responses so agents can identify and price every pool.
var dexPairCompactKeep = []string{
	"chainId", "dexId", "url", "pairAddress",
	"baseToken", "quoteToken", "priceNative", "priceUsd",
	"txns", "volume", "priceChange", "liquidity",
	"fdv", "marketCap", "pairCreatedAt",
}

type dexToken struct {
	Address string `json:"address"`
	Name    string `json:"name"`
	Symbol  string `json:"symbol"`
}

type dexTxnCount struct {
	Buys  int `json:"buys"`
	Sells int `json:"sells"`
}

type dexLiquidity struct {
	USD   float64 `json:"usd"`
	Base  float64 `json:"base"`
	Quote float64 `json:"quote"`
}

type dexPairInfo struct {
	Websites []json.RawMessage `json:"websites"`
	Socials  []json.RawMessage `json:"socials"`
}

type dexPair struct {
	ChainID       string                 `json:"chainId"`
	DexID         string                 `json:"dexId"`
	URL           string                 `json:"url"`
	PairAddress   string                 `json:"pairAddress"`
	Labels        []string               `json:"labels"`
	BaseToken     dexToken               `json:"baseToken"`
	QuoteToken    dexToken               `json:"quoteToken"`
	PriceNative   string                 `json:"priceNative"`
	PriceUSD      string                 `json:"priceUsd"`
	Txns          map[string]dexTxnCount `json:"txns"`
	Volume        map[string]float64     `json:"volume"`
	PriceChange   map[string]float64     `json:"priceChange"`
	Liquidity     *dexLiquidity          `json:"liquidity"`
	FDV           float64                `json:"fdv"`
	MarketCap     float64                `json:"marketCap"`
	PairCreatedAt int64                  `json:"pairCreatedAt"`
	Info          *dexPairInfo           `json:"info"`
	Boosts        *struct {
		Active int `json:"active"`
	} `json:"boosts"`
}

func (p dexPair) liquidityUSD() float64 {
	if p.Liquidity == nil {
		return 0
	}
	return p.Liquidity.USD
}

func (p dexPair) priceUSD() float64 {
	v, err := strconv.ParseFloat(p.PriceUSD, 64)
	if err != nil {
		return 0
	}
	return v
}

// ageHours returns the pair age in hours, or -1 when the API omits pairCreatedAt.
func (p dexPair) ageHours(now time.Time) float64 {
	if p.PairCreatedAt <= 0 {
		return -1
	}
	return round2(now.Sub(time.UnixMilli(p.PairCreatedAt)).Hours())
}

// buyRatio returns buys/(buys+sells) for a txns window, or -1 when there were no trades.
func (p dexPair) buyRatio(window string) float64 {
	t, ok := p.Txns[window]
	if !ok || t.Buys+t.Sells == 0 {
		return -1
	}
	return round2(float64(t.Buys) / float64(t.Buys+t.Sells))
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// optFloat maps the internal "unknown" sentinel (negative) to nil so JSON
// output carries null-free omission instead of a misleading -1.
func optFloat(v float64) *float64 {
	if v < 0 {
		return nil
	}
	return &v
}

func floatOr(p *float64, def float64) float64 {
	if p == nil {
		return def
	}
	return *p
}

// dexPairRow is the flattened, agent-friendly view of one pair.
type dexPairRow struct {
	ChainID      string   `json:"chainId"`
	DexID        string   `json:"dexId"`
	PairAddress  string   `json:"pairAddress"`
	BaseSymbol   string   `json:"baseSymbol"`
	BaseAddress  string   `json:"baseAddress"`
	QuoteSymbol  string   `json:"quoteSymbol"`
	PriceUSD     float64  `json:"priceUsd"`
	LiquidityUSD float64  `json:"liquidityUsd"`
	VolumeH24    float64  `json:"volumeH24"`
	ChangeH1     *float64 `json:"changeH1"`
	ChangeH24    *float64 `json:"changeH24"`
	BuysH24      int      `json:"buysH24"`
	SellsH24     int      `json:"sellsH24"`
	BuyRatioH24  *float64 `json:"buyRatioH24,omitempty"`
	AgeHours     *float64 `json:"ageHours,omitempty"`
	URL          string   `json:"url"`
	TokenSide    string   `json:"tokenSide,omitempty"`
	Note         string   `json:"note,omitempty"`
	Suspect      []string `json:"suspect,omitempty"`
}

func newDexPairRow(p dexPair, now time.Time) dexPairRow {
	h24 := p.Txns["h24"]
	return dexPairRow{
		ChainID:      p.ChainID,
		DexID:        p.DexID,
		PairAddress:  p.PairAddress,
		BaseSymbol:   p.BaseToken.Symbol,
		BaseAddress:  p.BaseToken.Address,
		QuoteSymbol:  p.QuoteToken.Symbol,
		PriceUSD:     p.priceUSD(),
		LiquidityUSD: round2(p.liquidityUSD()),
		VolumeH24:    round2(p.Volume["h24"]),
		ChangeH1:     priceChangeAt(p, "h1"),
		ChangeH24:    priceChangeAt(p, "h24"),
		BuysH24:      h24.Buys,
		SellsH24:     h24.Sells,
		BuyRatioH24:  optFloat(p.buyRatio("h24")),
		AgeHours:     optFloat(p.ageHours(now)),
		URL:          p.URL,
	}
}

func rowsToMaps(v any) []map[string]any {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out []map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

// decodeDexPairs accepts every pair-carrying response shape the API uses:
// a bare array (/tokens/v1, /token-pairs/v1), {"pairs": [...]} (search, pairs),
// and {"pair": {...}}.
func decodeDexPairs(raw json.RawMessage) ([]dexPair, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var pairs []dexPair
		if err := json.Unmarshal(raw, &pairs); err != nil {
			return nil, fmt.Errorf("decoding pairs: %w", err)
		}
		return pairs, nil
	}
	var env struct {
		Pairs []dexPair `json:"pairs"`
		Pair  *dexPair  `json:"pair"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("decoding pairs: %w", err)
	}
	if len(env.Pairs) == 0 && env.Pair != nil {
		return []dexPair{*env.Pair}, nil
	}
	return env.Pairs, nil
}

// dexGet issues a live GET that skips the response cache: these commands
// report current prices, so a cached body is never acceptable.
func dexGet(ctx context.Context, c *client.Client, path string, params map[string]string) (json.RawMessage, error) {
	return c.GetNoCache(ctx, path, params)
}

func dexPathSegment(v string) string { return url.PathEscape(strings.TrimSpace(v)) }

// dexPath fills a documented path template. Each value must already be
// escaped with dexPathSegment (comma-joined lists keep their literal commas).
func dexPath(template string, kv ...string) string {
	return strings.NewReplacer(kv...).Replace(template)
}

// isCaseInsensitiveAddress reports whether addr on chainID uses a
// case-insensitive encoding. Pure 0x-prefixed hex addresses (EVM chains and
// raw hex addresses without Move "::" type suffixes) vary only in EIP-55
// checksum casing; Base58/Base64/Move-type addresses such as Solana, Tron,
// TON and Sui coin types are case-sensitive.
func isCaseInsensitiveAddress(chainID, addr string) bool {
	switch strings.ToLower(strings.TrimSpace(chainID)) {
	case "solana", "tron", "ton", "xrpl", "stellar", "algorand", "cardano":
		return false
	}
	if len(addr) <= 2 || addr[0] != '0' || (addr[1] != 'x' && addr[1] != 'X') {
		return false
	}
	for i := 2; i < len(addr); i++ {
		c := addr[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func addressKey(chainID, addr string) string {
	addr = strings.TrimSpace(addr)
	if isCaseInsensitiveAddress(chainID, addr) {
		return strings.ToLower(addr)
	}
	return addr
}

func addressesEqual(chainID, a, b string) bool {
	return addressKey(chainID, a) == addressKey(chainID, b)
}

// splitAddressesForChain splits comma/space/newline separated addresses, trims,
// and dedupes while preserving order and chain-appropriate letter case.
func splitAddressesForChain(chainID string, values ...string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range values {
		for _, part := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' }) {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			key := addressKey(chainID, part)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, part)
		}
	}
	return out
}

// splitAddresses splits comma/space/newline separated values, trims, and
// dedupes while preserving exact case for non-hex values.
func splitAddresses(values ...string) []string {
	return splitAddressesForChain("", values...)
}

// readAddressFileForChain reads the operator-supplied --file list and dedupes
// with chain-appropriate address casing.
func readAddressFileForChain(chainID, path string) ([]string, error) {
	f, err := os.Open(filepath.Clean(path)) // #nosec G304 -- operator-chosen input file, read-only
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines = append(lines, line)
	}
	return splitAddressesForChain(chainID, lines...), sc.Err()
}

type dexFetchFailure struct {
	Request string   `json:"request"`
	Tokens  []string `json:"tokens,omitempty"`
	Error   string   `json:"error"`
}

// failedTokenSet returns the chain-normalized address keys covered by failed
// requests, so callers can report them as lookup failures instead of "not found".
func failedTokenSet(chainID string, failures []dexFetchFailure) map[string]bool {
	out := map[string]bool{}
	for _, f := range failures {
		for _, t := range f.Tokens {
			out[addressKey(chainID, t)] = true
		}
	}
	return out
}

// quoteSideChangeNote explains null change fields on quote-side rows. The
// pair's priceChange is the base token's move against the quote token, which
// says nothing about the quote token's own USD move (SOL +100% vs USDC does not
// mean USDC fell 50% in USD), so no change is derived from it.
const quoteSideChangeNote = "price change unavailable for quote-side token"

// priceChangeAt returns the pair's price change for a window, nil when the API
// omitted it.
func priceChangeAt(p dexPair, window string) *float64 {
	v, ok := p.PriceChange[window]
	if !ok {
		return nil
	}
	return &v
}

// quoteSideBuyRatio converts the base token's buy ratio into the quote
// token's: a buy of the base is a sell of the quote.
func quoteSideBuyRatio(row dexPairRow) *float64 {
	if row.BuyRatioH24 == nil {
		return nil
	}
	r := round2(1 - *row.BuyRatioH24)
	return &r
}

// tokenSideQuote returns the symbol and USD price of token in pair p. When the
// token is the quote side, the USD price is the base USD price divided by the
// native (quote-denominated) price; 0 means it could not be derived.
func tokenSideQuote(p dexPair, token string) (string, float64) {
	if addressesEqual(p.ChainID, p.BaseToken.Address, token) {
		return p.BaseToken.Symbol, p.priceUSD()
	}
	price := 0.0
	if native, err := strconv.ParseFloat(p.PriceNative, 64); err == nil && native > 0 && p.priceUSD() > 0 {
		price = p.priceUSD() / native
	}
	return p.QuoteToken.Symbol, price
}

// fetchPairsForTokens resolves pairs for any number of token addresses on one
// chain, chunked to the 30-address batch limit. The client's rate limiter
// paces the calls. Chunk failures are reported, not swallowed.
func fetchPairsForTokens(ctx context.Context, c *client.Client, chainID string, addrs []string) ([]dexPair, []dexFetchFailure) {
	var all []dexPair
	var failures []dexFetchFailure
	for start := 0; start < len(addrs); start += dexTokensBatchLimit {
		end := start + dexTokensBatchLimit
		if end > len(addrs) {
			end = len(addrs)
		}
		chunk := make([]string, 0, end-start)
		for _, a := range addrs[start:end] {
			chunk = append(chunk, dexPathSegment(a))
		}
		path := dexPath("/tokens/v1/{chainId}/{tokenAddresses}", "{chainId}", dexPathSegment(chainID), "{tokenAddresses}", strings.Join(chunk, ","))
		raw, err := dexGet(ctx, c, path, nil)
		if err != nil {
			failures = append(failures, dexFetchFailure{Request: fmt.Sprintf("%s tokens %d-%d", chainID, start+1, end), Tokens: addrs[start:end], Error: err.Error()})
			continue
		}
		pairs, err := decodeDexPairs(raw)
		if err != nil {
			failures = append(failures, dexFetchFailure{Request: fmt.Sprintf("%s tokens %d-%d", chainID, start+1, end), Tokens: addrs[start:end], Error: err.Error()})
			continue
		}
		all = append(all, pairs...)
	}
	return all, failures
}

// bestPairForToken returns the highest-liquidity pair that holds the token on
// either side.
func bestPairForToken(pairs []dexPair, chainID, token string) (dexPair, bool) {
	var best dexPair
	found := false
	for _, p := range pairs {
		if !strings.EqualFold(p.ChainID, chainID) {
			continue
		}
		if !addressesEqual(chainID, p.BaseToken.Address, token) && !addressesEqual(chainID, p.QuoteToken.Address, token) {
			continue
		}
		// Deepest pool wins whichever side holds the token.
		if !found || p.liquidityUSD() > best.liquidityUSD() {
			best = p
			found = true
		}
	}
	return best, found
}

// tokenViewRow is newDexPairRow seen from the requested token. When the token
// is the pair's quote side, price, change, buy ratio and buys/sells are
// converted to describe that token, the change fields are null (see
// quoteSideChangeNote) and TokenSide is "quote".
func tokenViewRow(p dexPair, token string, now time.Time) dexPairRow {
	row := newDexPairRow(p, now)
	if addressesEqual(p.ChainID, p.BaseToken.Address, token) || !addressesEqual(p.ChainID, p.QuoteToken.Address, token) {
		return row
	}
	_, row.PriceUSD = tokenSideQuote(p, token)
	row.ChangeH1, row.ChangeH24, row.Note = nil, nil, quoteSideChangeNote
	row.BuyRatioH24 = quoteSideBuyRatio(row)
	row.BuysH24, row.SellsH24 = row.SellsH24, row.BuysH24
	row.TokenSide = "quote"
	return row
}

func sortPairsByLiquidity(pairs []dexPair) {
	sort.SliceStable(pairs, func(i, j int) bool { return pairs[i].liquidityUSD() > pairs[j].liquidityUSD() })
}
