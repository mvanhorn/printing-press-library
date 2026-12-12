// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: price many tokens from their deepest pools.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// priceDeepLookupMax is the largest token list priced from every pool per
// token (one request each). Longer lists use the 30-address batch endpoint,
// which returns DEX Screener's main pair per token.
const priceDeepLookupMax = 10

type priceRow struct {
	TokenAddress string   `json:"tokenAddress"`
	Symbol       string   `json:"symbol"`
	PriceUSD     float64  `json:"priceUsd"`
	ChangeH24    *float64 `json:"changeH24"`
	LiquidityUSD float64  `json:"liquidityUsd"`
	VolumeH24    float64  `json:"volumeH24"`
	BuyRatioH24  *float64 `json:"buyRatioH24,omitempty"`
	DexID        string   `json:"dexId"`
	PairAddress  string   `json:"pairAddress"`
	Note         string   `json:"note,omitempty"`
}

type priceView struct {
	ChainID       string            `json:"chainId"`
	Lookup        string            `json:"lookup"`
	Requested     int               `json:"requested"`
	Prices        []priceRow        `json:"prices"`
	NotFound      []string          `json:"not_found"`
	LookupFailed  []string          `json:"lookup_failed"`
	FetchFailures []dexFetchFailure `json:"fetch_failures,omitempty"`
}

// buildPriceBoard prices each token from its best pair. Tokens whose lookup
// request failed go to LookupFailed, not NotFound.
func buildPriceBoard(pairs []dexPair, chainID string, tokens []string, failed map[string]bool, now time.Time) priceView {
	view := priceView{ChainID: chainID, Requested: len(tokens), Prices: []priceRow{}, NotFound: []string{}, LookupFailed: []string{}}
	for _, tok := range tokens {
		best, ok := bestPairForToken(pairs, chainID, tok)
		if !ok {
			if failed[addressKey(chainID, tok)] {
				view.LookupFailed = append(view.LookupFailed, tok)
			} else {
				view.NotFound = append(view.NotFound, tok)
			}
			continue
		}
		row := tokenViewRow(best, tok, now)
		symbol, price := tokenSideQuote(best, tok)
		view.Prices = append(view.Prices, priceRow{
			TokenAddress: tok,
			Symbol:       symbol,
			PriceUSD:     price,
			ChangeH24:    row.ChangeH24,
			LiquidityUSD: row.LiquidityUSD,
			VolumeH24:    row.VolumeH24,
			BuyRatioH24:  row.BuyRatioH24,
			DexID:        row.DexID,
			PairAddress:  row.PairAddress,
			Note:         row.Note,
		})
	}
	return view
}

func newNovelPriceCmd(flags *rootFlags) *cobra.Command {
	var file string
	cmd := &cobra.Command{
		Use:   "price [chainId] [tokenAddress,...]",
		Short: "Price any number of tokens in one table, each from its deepest pool.",
		Long: strings.Trim(`
Price many tokens on one chain in a single table. Up to 10 tokens are priced
from their deepest pool (every pool is read per token, like best-pool). Longer
lists are batched 30 addresses per request, the API's limit, and use the main
pair DEX Screener returns for each token; the "lookup" field says which mode ran.

Use this command for current prices of many tokens in one table. It stores nothing.
Do NOT use it to see change since a previous check; use 'snapshot --diff' instead.
For one token's full pool breakdown use 'best-pool'.`, "\n"),
		Example: strings.Trim(`
  dexscreener-pp-cli price solana So11111111111111111111111111111111111111112,JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN --agent
  dexscreener-pp-cli price base --file watchlist.txt`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "chainId=solana;tokenAddress=So11111111111111111111111111111111111111112,JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) && requiredInputWaived() {
				return writeDryRun(cmd.OutOrStdout(), flags, "price")
			}
			if len(args) < 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("price needs <chainId> and token addresses (positional or --file)"))
			}
			chainID := strings.TrimSpace(args[0])
			tokens := splitAddressesForChain(chainID, args[1:]...)
			if file != "" {
				fromFile, err := readAddressFileForChain(chainID, file)
				if err != nil {
					return usageErr(fmt.Errorf("reading --file %s: %w", file, err))
				}
				tokens = splitAddressesForChain(chainID, append(tokens, fromFile...)...)
			}
			if len(tokens) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("no token addresses given; pass them comma-separated or with --file"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "price")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			var pairs []dexPair
			var failures []dexFetchFailure
			lookup := "batch-main-pair"
			requests := (len(tokens) + dexTokensBatchLimit - 1) / dexTokensBatchLimit
			if len(tokens) <= priceDeepLookupMax {
				// Few tokens: read every pool per token so each price comes from
				// the deepest pool, matching best-pool.
				lookup = "per-token-all-pools"
				requests = len(tokens)
				for _, tok := range tokens {
					path := dexPath("/token-pairs/v1/{chainId}/{tokenAddress}", "{chainId}", dexPathSegment(chainID), "{tokenAddress}", dexPathSegment(tok))
					raw, err := dexGet(ctx, c, path, nil)
					if err != nil {
						failures = append(failures, dexFetchFailure{Request: tok, Tokens: []string{tok}, Error: err.Error()})
						continue
					}
					got, err := decodeDexPairs(raw)
					if err != nil {
						failures = append(failures, dexFetchFailure{Request: tok, Tokens: []string{tok}, Error: err.Error()})
						continue
					}
					pairs = append(pairs, got...)
				}
			} else {
				pairs, failures = fetchPairsForTokens(ctx, c, chainID, tokens)
			}
			if len(failures) > 0 && len(failures) >= requests {
				return fmt.Errorf("all %d price lookups failed: %s", len(failures), failures[0].Error)
			}
			view := buildPriceBoard(pairs, chainID, tokens, failedTokenSet(chainID, failures), time.Now())
			view.FetchFailures = failures
			view.Lookup = lookup
			if len(failures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d lookups failed; prices cover %d of %d tokens\n", len(failures), len(view.Prices), len(tokens))
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				if len(view.Prices) > 0 {
					if err := printAutoTable(w, rowsToMaps(view.Prices)); err != nil {
						return err
					}
				}
				if len(view.NotFound) > 0 {
					fmt.Fprintf(w, "\nNo pairs found for: %s\n", terminalText(w, strings.Join(view.NotFound, ", ")))
				}
				if len(view.LookupFailed) > 0 {
					fmt.Fprintf(w, "\nLookup failed for: %s\n", terminalText(w, strings.Join(view.LookupFailed, ", ")))
				}
				return nil
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "note", "buyRatioH24")
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "File with token addresses, one per line or comma-separated (# comments allowed)")
	return cmd
}
