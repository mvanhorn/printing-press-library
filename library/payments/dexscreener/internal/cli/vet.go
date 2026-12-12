// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written novel command: one-token due-diligence sheet from pools plus
// paid orders.
// pp:data-source live

package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type vetOrder struct {
	Type             string  `json:"type"`
	Status           string  `json:"status"`
	PaymentTimestamp int64   `json:"paymentTimestamp"`
	PaidAt           string  `json:"paidAt,omitempty"`
	AgeHours         float64 `json:"ageHours"`
}

type vetView struct {
	ChainID           string      `json:"chainId"`
	TokenAddress      string      `json:"tokenAddress"`
	Symbol            string      `json:"symbol"`
	Name              string      `json:"name"`
	PoolCount         int         `json:"pool_count"`
	PoolsTruncated    bool        `json:"pools_truncated,omitempty"`
	TotalLiquidityUSD float64     `json:"total_liquidity_usd"`
	TopPoolShare      float64     `json:"top_pool_liquidity_share"`
	BestPair          *dexPairRow `json:"best_pair"`
	OldestPairAgeHrs  *float64    `json:"oldest_pair_age_hours,omitempty"`
	BuysH24           int         `json:"buys_h24"`
	SellsH24          int         `json:"sells_h24"`
	HasSocials        bool        `json:"has_socials"`
	HasWebsites       bool        `json:"has_websites"`
	ActiveBoosts      int         `json:"active_boosts"`
	Orders            []vetOrder  `json:"orders"`
	Flags             []string    `json:"flags"`
	OrdersError       string      `json:"orders_error,omitempty"`
}

// isActiveOrder reports whether a paid order was not cancelled or rejected.
func isActiveOrder(o vetOrder) bool {
	switch strings.ToLower(o.Status) {
	case "cancelled", "canceled", "rejected":
		return false
	}
	return true
}

// isAdOrder reports whether a paid order is an ad placement of any kind
// (tokenAd, trendingBarAd, ...) that was not cancelled or rejected.
func isAdOrder(o vetOrder) bool {
	return strings.HasSuffix(strings.ToLower(o.Type), "ad") && isActiveOrder(o)
}

// buildVet computes the due-diligence sheet. Flags are fixed threshold rules
// so the output is reproducible.
func buildVet(pairs []dexPair, orders []vetOrder, chainID, token string, now time.Time) vetView {
	v := vetView{ChainID: chainID, TokenAddress: token, PoolCount: len(pairs), PoolsTruncated: len(pairs) >= dexPairsPerTokenLimit, Orders: []vetOrder{}, Flags: []string{}}
	oldest := -1.0
	sorted := append([]dexPair(nil), pairs...)
	sortPairsByLiquidity(sorted)
	for _, p := range sorted {
		v.TotalLiquidityUSD += p.liquidityUSD()
		if age := p.ageHours(now); age > oldest {
			oldest = age
		}
		// Txns count trades of the base token; on a quote-side pool a buy of
		// the base is a sell of the requested token.
		h := p.Txns["h24"]
		if addressesEqual(chainID, p.BaseToken.Address, token) {
			v.BuysH24 += h.Buys
			v.SellsH24 += h.Sells
		} else if addressesEqual(chainID, p.QuoteToken.Address, token) {
			v.BuysH24 += h.Sells
			v.SellsH24 += h.Buys
		}
		if p.Info != nil {
			v.HasSocials = v.HasSocials || len(p.Info.Socials) > 0
			v.HasWebsites = v.HasWebsites || len(p.Info.Websites) > 0
		}
		if p.Boosts != nil && p.Boosts.Active > v.ActiveBoosts {
			v.ActiveBoosts = p.Boosts.Active
		}
	}
	v.TotalLiquidityUSD = round2(v.TotalLiquidityUSD)
	v.OldestPairAgeHrs = optFloat(oldest)
	if len(sorted) > 0 {
		best := tokenViewRow(sorted[0], token, now)
		v.BestPair = &best
		tok := sorted[0].BaseToken
		if !addressesEqual(chainID, tok.Address, token) {
			tok = sorted[0].QuoteToken
		}
		v.Symbol, v.Name = tok.Symbol, tok.Name
		if v.TotalLiquidityUSD > 0 {
			v.TopPoolShare = round2(sorted[0].liquidityUSD() / v.TotalLiquidityUSD)
		}
	}
	for _, o := range orders {
		if o.PaymentTimestamp > 0 {
			paid := time.UnixMilli(o.PaymentTimestamp)
			o.PaidAt = paid.UTC().Format(time.RFC3339)
			o.AgeHours = round2(now.Sub(paid).Hours())
		}
		v.Orders = append(v.Orders, o)
	}

	add := func(flag string) { v.Flags = append(v.Flags, flag) }
	if len(pairs) == 0 {
		add("no_pools")
	}
	if len(pairs) > 0 && v.TotalLiquidityUSD < 10000 {
		add("liquidity_under_10k")
	}
	if v.OldestPairAgeHrs != nil && *v.OldestPairAgeHrs < 24 {
		add("pair_age_under_24h")
	}
	if v.SellsH24 > 0 && v.SellsH24 >= 2*v.BuysH24 {
		add("sells_exceed_buys_2x")
	}
	if len(pairs) > 0 && !v.HasSocials && !v.HasWebsites {
		add("no_socials")
	}
	if len(pairs) >= 3 && v.TopPoolShare > 0 && v.TopPoolShare < 0.5 {
		add("fragmented_liquidity")
	}
	for _, o := range v.Orders {
		if o.Type == "communityTakeover" && isActiveOrder(o) && !containsString(v.Flags, "cto") {
			add("cto")
		}
		if isAdOrder(o) && o.PaymentTimestamp > 0 && o.AgeHours <= 24 && !containsString(v.Flags, "paid_ad_last_24h") {
			add("paid_ad_last_24h")
		}
	}
	if v.ActiveBoosts > 0 {
		add("actively_boosted")
	}
	return v
}

func newNovelVetCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "vet [chainId] [tokenAddress]",
		Short: "Get red flags and paid-promotion history for one token in one command.",
		Long: strings.Trim(`
Combine every pool for a token with its paid DEX Screener orders (ads and
community takeovers) into one due-diligence sheet with fixed,
threshold-based flags: no_pools, liquidity_under_10k, pair_age_under_24h,
sells_exceed_buys_2x, no_socials, fragmented_liquidity, cto,
paid_ad_last_24h and actively_boosted.

Use this command to get red-flag checks and paid-promotion history for ONE token before buying or listing it.
Do NOT use it to pick a trading pool; use 'best-pool' instead.`, "\n"),
		Example: strings.Trim(`
  dexscreener-pp-cli vet solana JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN --agent
  dexscreener-pp-cli vet solana JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN --select flags,orders`, "\n"),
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
				return writeDryRun(cmd.OutOrStdout(), flags, "vet")
			}
			if len(args) < 2 || strings.TrimSpace(args[0]) == "" || strings.TrimSpace(args[1]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("vet needs <chainId> <tokenAddress>, e.g. vet solana JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN"))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "vet")
			}
			chainID, token := strings.TrimSpace(args[0]), strings.TrimSpace(args[1])
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			kv := []string{"{chainId}", dexPathSegment(chainID), "{tokenAddress}", dexPathSegment(token)}
			raw, err := dexGet(ctx, c, dexPath("/token-pairs/v1/{chainId}/{tokenAddress}", kv...), nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			pairs, err := decodeDexPairs(raw)
			if err != nil {
				return err
			}
			var orders []vetOrder
			ordersErr := ""
			if rawOrders, err := dexGet(ctx, c, dexPath("/orders/v1/{chainId}/{tokenAddress}", kv...), nil); err != nil {
				ordersErr = err.Error()
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: paid-orders lookup failed; promotion flags are incomplete: %v\n", err)
			} else {
				var env struct {
					Orders []vetOrder `json:"orders"`
				}
				if err := json.Unmarshal(rawOrders, &env); err != nil {
					// Older responses were a bare array.
					if err2 := json.Unmarshal(rawOrders, &orders); err2 != nil {
						ordersErr = "unrecognized orders response: " + err.Error()
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: could not decode paid orders; promotion flags are incomplete: %v\n", err)
					}
				} else {
					orders = env.Orders
				}
			}
			view := buildVet(pairs, orders, chainID, token, time.Now())
			view.OrdersError = ordersErr
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s (%s) on %s\n", terminalText(w, view.Symbol), terminalText(w, view.Name), terminalText(w, chainID))
				poolCount := fmt.Sprintf("%d", view.PoolCount)
				if view.PoolsTruncated {
					poolCount += "+"
				}
				fmt.Fprintf(w, "pools %s  total liquidity $%.0f  top pool share %.0f%%  oldest pair %s\n", poolCount, view.TotalLiquidityUSD, view.TopPoolShare*100, fmtHours(view.OldestPairAgeHrs))
				fmt.Fprintf(w, "24h buys %d / sells %d  socials %v  websites %v  active boosts %d\n", view.BuysH24, view.SellsH24, view.HasSocials, view.HasWebsites, view.ActiveBoosts)
				fmt.Fprintf(w, "paid orders: %d\n", len(view.Orders))
				for _, o := range view.Orders {
					fmt.Fprintf(w, "  %s %s %s\n", terminalText(w, o.Type), terminalText(w, o.Status), terminalText(w, o.PaidAt))
				}
				if len(view.Flags) == 0 {
					fmt.Fprintln(w, "flags: none")
				} else {
					fmt.Fprintf(w, "flags: %s\n", strings.Join(view.Flags, ", "))
				}
				return nil
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, "paidAt", "paymentTimestamp", "ageHours")
		},
	}
	return cmd
}

func fmtHours(h *float64) string {
	if h == nil {
		return "unknown"
	}
	return fmt.Sprintf("%.1fh", *h)
}
