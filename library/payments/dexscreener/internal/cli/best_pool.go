// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: rank every pool for one token by liquidity.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type bestPoolView struct {
	ChainID        string       `json:"chainId"`
	TokenAddress   string       `json:"tokenAddress"`
	Symbol         string       `json:"symbol,omitempty"`
	PoolCount      int          `json:"pool_count"`
	PoolsTruncated bool         `json:"pools_truncated,omitempty"`
	QualifyingPool int          `json:"qualifying_pools"`
	Best           *dexPairRow  `json:"best"`
	PriceSpreadPct float64      `json:"price_spread_pct"`
	Pools          []dexPairRow `json:"pools"`
	Note           string       `json:"note,omitempty"`
}

// buildBestPool ranks pools for token and computes the price spread across
// pools whose liquidity clears minLiquidity.
func buildBestPool(pairs []dexPair, chainID, token, quote string, minLiquidity float64, limit int, now time.Time) bestPoolView {
	view := bestPoolView{ChainID: chainID, TokenAddress: token, PoolCount: len(pairs), PoolsTruncated: len(pairs) >= dexPairsPerTokenLimit, Pools: []dexPairRow{}}
	var kept []dexPair
	for _, p := range pairs {
		if quote != "" && !strings.EqualFold(p.QuoteToken.Symbol, quote) && !strings.EqualFold(p.BaseToken.Symbol, quote) {
			continue
		}
		if p.liquidityUSD() < minLiquidity {
			continue
		}
		kept = append(kept, p)
	}
	sortPairsByLiquidity(kept)
	view.QualifyingPool = len(kept)
	if len(kept) == 0 {
		view.Note = "no pool matched the quote and liquidity filters; lower --min-liquidity or drop --quote"
		return view
	}
	best := tokenViewRow(kept[0], token, now)
	view.Best = &best
	if addressesEqual(chainID, kept[0].BaseToken.Address, token) {
		view.Symbol = kept[0].BaseToken.Symbol
	} else {
		view.Symbol = kept[0].QuoteToken.Symbol
	}
	// Spread compares the requested token's USD price in every pool; quote-side
	// pools use the derived price, so all prices describe the same asset.
	lo, hi := 0.0, 0.0
	for _, p := range kept {
		_, price := tokenSideQuote(p, token)
		if price <= 0 {
			continue
		}
		if lo == 0 || price < lo {
			lo = price
		}
		if price > hi {
			hi = price
		}
	}
	if bp := best.PriceUSD; bp > 0 && hi > 0 {
		view.PriceSpreadPct = round2((hi - lo) / bp * 100)
	}
	for i, p := range kept {
		if limit > 0 && i >= limit {
			break
		}
		view.Pools = append(view.Pools, tokenViewRow(p, token, now))
	}
	return view
}

func newNovelBestPoolCmd(flags *rootFlags) *cobra.Command {
	var quote string
	var minLiquidity float64
	var limit int
	cmd := &cobra.Command{
		Use:   "best-pool [chainId] [tokenAddress]",
		Short: "Find the deepest pool for a token and see how far other pools' prices drift from it.",
		Long: strings.Trim(`
Rank every DEX pool for one token by USD liquidity and report the deepest one,
plus the price spread across the pools that clear --min-liquidity.

Use this command to find which single pool to trade or price ONE token from.
Do NOT use it to price many tokens at once; use 'price' instead.
Do NOT use it for risk flags; use 'vet' instead.`, "\n"),
		Example: strings.Trim(`
  dexscreener-pp-cli best-pool solana JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN --agent
  dexscreener-pp-cli best-pool solana JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN --quote USDC --min-liquidity 50000`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "chainId=solana;tokenAddress=JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) && requiredInputWaived() {
				return writeDryRun(cmd.OutOrStdout(), flags, "best-pool")
			}
			if len(args) < 2 || strings.TrimSpace(args[0]) == "" || strings.TrimSpace(args[1]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("best-pool needs <chainId> <tokenAddress>, e.g. best-pool solana JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN"))
			}
			if minLiquidity < 0 || limit < 0 {
				return usageErr(fmt.Errorf("--min-liquidity and --limit must be non-negative"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "best-pool")
			}
			chainID, token := strings.TrimSpace(args[0]), strings.TrimSpace(args[1])
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			raw, err := dexGet(ctx, c, dexPath("/token-pairs/v1/{chainId}/{tokenAddress}", "{chainId}", dexPathSegment(chainID), "{tokenAddress}", dexPathSegment(token)), nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			pairs, err := decodeDexPairs(raw)
			if err != nil {
				return err
			}
			view := buildBestPool(pairs, chainID, token, quote, minLiquidity, limit, time.Now())
			if len(pairs) == 0 {
				view.Note = "DEX Screener returned no pools for this token; check the chain id and that the address is a token (not a pair) address"
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				if view.Best != nil {
					fmt.Fprintf(w, "Best pool for %s on %s: %s %s/%s  liquidity $%.0f  price $%g  spread %.2f%%\n\n",
						terminalText(w, view.Symbol), terminalText(w, chainID), terminalText(w, view.Best.DexID),
						terminalText(w, view.Best.BaseSymbol), terminalText(w, view.Best.QuoteSymbol),
						view.Best.LiquidityUSD, view.Best.PriceUSD, view.PriceSpreadPct)
				}
				if len(view.Pools) == 0 {
					fmt.Fprintln(w, terminalText(w, view.Note))
					return nil
				}
				return printAutoTable(w, rowsToMaps(view.Pools))
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "tokenSide", "note", "buyRatioH24", "ageHours")
		},
	}
	cmd.Flags().StringVar(&quote, "quote", "", "Only consider pools quoted in this token symbol (e.g. USDC, SOL, WETH)")
	cmd.Flags().Float64Var(&minLiquidity, "min-liquidity", 0, "Ignore pools with less than this much USD liquidity")
	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum ranked pools to list")
	return cmd
}
