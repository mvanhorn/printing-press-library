// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: union the promoted-token feeds and enrich them
// with live market data.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/payments/dexscreener/internal/cliutil"

	"github.com/spf13/cobra"
)

// freshFeeds maps a --source name to its feed path and the reason label it adds.
var freshFeeds = []struct {
	Name   string
	Path   string
	Reason string
}{
	{"boosts", "/token-boosts/latest/v1", "boosted"},
	{"profiles", "/token-profiles/latest/v1", "profile"},
	{"takeovers", "/community-takeovers/latest/v1", "community-takeover"},
	{"ads", "/ads/latest/v1", "ad"},
}

type freshFeedItem struct {
	ChainID      string  `json:"chainId"`
	TokenAddress string  `json:"tokenAddress"`
	TotalAmount  float64 `json:"totalAmount"`
}

type freshCandidate struct {
	ChainID      string
	TokenAddress string
	Reasons      []string
	BoostTotal   float64
}

type freshRow struct {
	ChainID      string   `json:"chainId"`
	TokenAddress string   `json:"tokenAddress"`
	Symbol       string   `json:"symbol"`
	Reasons      []string `json:"reasons"`
	BoostTotal   float64  `json:"boostTotal"`
	PriceUSD     float64  `json:"priceUsd"`
	LiquidityUSD float64  `json:"liquidityUsd"`
	VolumeH24    float64  `json:"volumeH24"`
	ChangeH1     *float64 `json:"changeH1"`
	BuyRatioH24  *float64 `json:"buyRatioH24,omitempty"`
	AgeHours     *float64 `json:"ageHours,omitempty"`
	PairAddress  string   `json:"pairAddress"`
	URL          string   `json:"url"`
	Note         string   `json:"note,omitempty"`
}

type freshView struct {
	Tokens        []freshRow        `json:"tokens"`
	ScannedTokens int               `json:"scanned_tokens"`
	Enriched      int               `json:"enriched_tokens"`
	NoMarketData  int               `json:"no_market_data"`
	LookupFailed  int               `json:"lookup_failed"`
	Sources       []string          `json:"sources"`
	FetchFailures []dexFetchFailure `json:"fetch_failures,omitempty"`
	Note          string            `json:"note,omitempty"`
}

// mergeFeedItems dedupes feed entries by chain+token and accumulates reasons.
func mergeFeedItems(order *[]string, byKey map[string]*freshCandidate, items []freshFeedItem, reason, chain string) {
	for _, it := range items {
		if it.ChainID == "" || it.TokenAddress == "" {
			continue
		}
		if chain != "" && !strings.EqualFold(it.ChainID, chain) {
			continue
		}
		key := strings.ToLower(it.ChainID) + "|" + addressKey(it.ChainID, it.TokenAddress)
		cand, ok := byKey[key]
		if !ok {
			cand = &freshCandidate{ChainID: it.ChainID, TokenAddress: it.TokenAddress}
			byKey[key] = cand
			*order = append(*order, key)
		}
		if !containsString(cand.Reasons, reason) {
			cand.Reasons = append(cand.Reasons, reason)
		}
		if it.TotalAmount > cand.BoostTotal {
			cand.BoostTotal = it.TotalAmount
		}
	}
}

func containsString(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func newNovelFreshCmd(flags *rootFlags) *cobra.Command {
	var sources string
	var chain string
	var minLiquidity float64
	var maxPairAge time.Duration
	var limit int
	var maxTokens int
	cmd := &cobra.Command{
		Use:   "fresh",
		Short: "See boosted, profiled, takeover and advertised tokens with their liquidity, age and momentum.",
		Long: strings.Trim(`
Union the latest boosted tokens, token profiles, community takeovers and ads,
dedupe them by chain and token, then look up live market data for each token in
batched requests and filter by liquidity and pair age. Each row says why the
token surfaced.

Use this command to see tokens DEX Screener is currently surfacing, enriched with market data.
Do NOT use it when you have a search term; use 'screen' instead.`, "\n"),
		Example: strings.Trim(`
  dexscreener-pp-cli fresh --chain solana --min-liquidity 10000 --agent
  dexscreener-pp-cli fresh --source boosts,takeovers --max-pair-age 24h`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) && requiredInputWaived() {
				return writeDryRun(cmd.OutOrStdout(), flags, "fresh")
			}
			wanted := splitAddresses(strings.ToLower(sources))
			for _, w := range wanted {
				known := false
				for _, f := range freshFeeds {
					known = known || f.Name == w
				}
				if !known {
					return usageErr(fmt.Errorf("--source %q is not one of boosts, profiles, takeovers, ads", w))
				}
			}
			if minLiquidity < 0 || maxPairAge < 0 || limit < 0 || maxTokens < 0 {
				return usageErr(fmt.Errorf("--min-liquidity, --max-pair-age, --limit and --max-tokens must be non-negative"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "fresh")
			}
			if cliutil.IsDogfoodEnv() && maxTokens > 30 {
				maxTokens = 30
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			view := freshView{Tokens: []freshRow{}}
			var order []string
			byKey := map[string]*freshCandidate{}
			for _, feed := range freshFeeds {
				if len(wanted) > 0 && !containsString(wanted, feed.Name) {
					continue
				}
				view.Sources = append(view.Sources, feed.Name)
				raw, err := dexGet(ctx, c, feed.Path, nil)
				if err != nil {
					view.FetchFailures = append(view.FetchFailures, dexFetchFailure{Request: feed.Name, Error: err.Error()})
					continue
				}
				var items []freshFeedItem
				if err := json.Unmarshal(raw, &items); err != nil {
					view.FetchFailures = append(view.FetchFailures, dexFetchFailure{Request: feed.Name, Error: err.Error()})
					continue
				}
				mergeFeedItems(&order, byKey, items, feed.Reason, chain)
			}
			if len(view.FetchFailures) == len(view.Sources) && len(view.Sources) > 0 {
				return fmt.Errorf("every feed request failed: %s", view.FetchFailures[0].Error)
			}
			if maxTokens > 0 && len(order) > maxTokens {
				view.Note = fmt.Sprintf("enriched the first %d of %d surfaced tokens; raise --max-tokens to scan more", maxTokens, len(order))
				order = order[:maxTokens]
			}
			view.ScannedTokens = len(order)

			// Group by chain so each /tokens/v1 batch stays on one chain.
			byChain := map[string][]string{}
			chainLabel := map[string]string{}
			var chains []string
			for _, key := range order {
				cand := byKey[key]
				chKey := strings.ToLower(cand.ChainID)
				if _, ok := byChain[chKey]; !ok {
					chains = append(chains, chKey)
					chainLabel[chKey] = cand.ChainID
				}
				byChain[chKey] = append(byChain[chKey], cand.TokenAddress)
			}
			var pairs []dexPair
			// Failed lookups keyed by chain|address: the same EVM address can
			// appear on several chains.
			failed := map[string]bool{}
			for _, chKey := range chains {
				ch := chainLabel[chKey]
				got, failures := fetchPairsForTokens(ctx, c, ch, byChain[chKey])
				pairs = append(pairs, got...)
				view.FetchFailures = append(view.FetchFailures, failures...)
				for addr := range failedTokenSet(ch, failures) {
					failed[chKey+"|"+addr] = true
				}
			}
			now := time.Now()
			for _, key := range order {
				cand := byKey[key]
				best, ok := bestPairForToken(pairs, cand.ChainID, cand.TokenAddress)
				if !ok {
					if failed[strings.ToLower(cand.ChainID)+"|"+addressKey(cand.ChainID, cand.TokenAddress)] {
						view.LookupFailed++
					} else {
						view.NoMarketData++
					}
					continue
				}
				view.Enriched++
				row := newDexPairRow(best, now)
				if row.LiquidityUSD < minLiquidity {
					continue
				}
				if maxPairAge > 0 && (row.AgeHours == nil || *row.AgeHours > maxPairAge.Hours()) {
					continue
				}
				symbol, price := tokenSideQuote(best, cand.TokenAddress)
				row = tokenViewRow(best, cand.TokenAddress, now)
				view.Tokens = append(view.Tokens, freshRow{
					ChainID: cand.ChainID, TokenAddress: cand.TokenAddress, Symbol: symbol,
					Reasons: cand.Reasons, BoostTotal: cand.BoostTotal, PriceUSD: price,
					LiquidityUSD: row.LiquidityUSD, VolumeH24: row.VolumeH24, ChangeH1: row.ChangeH1,
					BuyRatioH24: row.BuyRatioH24, AgeHours: row.AgeHours, PairAddress: row.PairAddress, URL: row.URL, Note: row.Note,
				})
			}
			sort.SliceStable(view.Tokens, func(i, j int) bool { return view.Tokens[i].LiquidityUSD > view.Tokens[j].LiquidityUSD })
			if limit > 0 && len(view.Tokens) > limit {
				view.Tokens = view.Tokens[:limit]
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d requests failed; results cover %d enriched tokens\n", len(view.FetchFailures), view.Enriched)
			}
			if len(view.Tokens) == 0 && view.Note == "" {
				view.Note = fmt.Sprintf("scanned %d surfaced tokens and none passed the filters; lower --min-liquidity or widen --max-pair-age", view.ScannedTokens)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				if len(view.Tokens) == 0 {
					fmt.Fprintln(cmd.OutOrStdout(), view.Note)
					return nil
				}
				return printAutoTable(cmd.OutOrStdout(), rowsToMaps(view.Tokens))
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "note", "buyRatioH24", "ageHours")
		},
	}
	cmd.Flags().StringVar(&sources, "source", "", "Comma-separated feeds: boosts, profiles, takeovers, ads (default all)")
	cmd.Flags().StringVar(&chain, "chain", "", "Only keep tokens on this chain id")
	cmd.Flags().Float64Var(&minLiquidity, "min-liquidity", 0, "Minimum USD liquidity of the token's deepest pair")
	cmd.Flags().DurationVar(&maxPairAge, "max-pair-age", 0, "Only tokens whose deepest pair is younger than this (e.g. 24h)")
	cmd.Flags().IntVar(&limit, "limit", 30, "Maximum tokens to return")
	cmd.Flags().IntVar(&maxTokens, "max-tokens", 120, "Maximum surfaced tokens to look up (bounds API calls)")
	return cmd
}
