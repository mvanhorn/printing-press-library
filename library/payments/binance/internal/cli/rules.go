// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type filterCheck struct {
	Filter string `json:"filter"`
	Pass   bool   `json:"pass"`
	Detail string `json:"detail"`
}

type orderCheck struct {
	symbolRules
	InputPrice   string        `json:"input_price,omitempty"`
	InputQty     string        `json:"input_qty,omitempty"`
	RoundedPrice string        `json:"rounded_price,omitempty"`
	RoundedQty   string        `json:"rounded_qty,omitempty"`
	Notional     string        `json:"notional,omitempty"`
	Valid        *bool         `json:"valid,omitempty"`
	Checks       []filterCheck `json:"checks,omitempty"`
}

// checkOrder rounds price down to tickSize and qty down to stepSize, then
// evaluates the rounded values against the price, lot and notional filters.
func checkOrder(r symbolRules, price, qty string) (orderCheck, error) {
	out := orderCheck{symbolRules: r, InputPrice: price, InputQty: qty}
	var err error
	if price != "" {
		if out.RoundedPrice, err = floorToStep(price, r.TickSize); err != nil {
			return out, usageErr(fmt.Errorf("--price: %w", err))
		}
	}
	if qty != "" {
		if out.RoundedQty, err = floorToStep(qty, r.StepSize); err != nil {
			return out, usageErr(fmt.Errorf("--qty: %w", err))
		}
	}
	add := func(name string, pass bool, detail string) {
		out.Checks = append(out.Checks, filterCheck{Filter: name, Pass: pass, Detail: detail})
	}
	nonZero := func(s string) bool { c, ok := ratCmp(s, "0"); return ok && c > 0 }
	if out.RoundedPrice != "" {
		ok := true
		detail := fmt.Sprintf("price %s rounded to tick %s", out.RoundedPrice, r.TickSize)
		if nonZero(r.MinPrice) {
			if c, _ := ratCmp(out.RoundedPrice, r.MinPrice); c < 0 {
				ok, detail = false, fmt.Sprintf("price %s below min %s", out.RoundedPrice, r.MinPrice)
			}
		}
		if nonZero(r.MaxPrice) {
			if c, _ := ratCmp(out.RoundedPrice, r.MaxPrice); c > 0 {
				ok, detail = false, fmt.Sprintf("price %s above max %s", out.RoundedPrice, r.MaxPrice)
			}
		}
		if c, _ := ratCmp(out.RoundedPrice, "0"); c <= 0 {
			ok, detail = false, fmt.Sprintf("price rounds to %s at tick %s", out.RoundedPrice, r.TickSize)
		}
		add("PRICE_FILTER", ok, detail)
	}
	if out.RoundedQty != "" {
		ok := true
		detail := fmt.Sprintf("qty %s rounded to step %s", out.RoundedQty, r.StepSize)
		if c, _ := ratCmp(out.RoundedQty, "0"); c <= 0 {
			ok, detail = false, fmt.Sprintf("qty rounds to %s at step %s", out.RoundedQty, r.StepSize)
		} else if c, _ := ratCmp(out.RoundedQty, r.MinQty); r.MinQty != "" && c < 0 {
			ok, detail = false, fmt.Sprintf("qty %s below min %s", out.RoundedQty, r.MinQty)
		}
		if nonZero(r.MaxQty) {
			if c, _ := ratCmp(out.RoundedQty, r.MaxQty); c > 0 {
				ok, detail = false, fmt.Sprintf("qty %s above max %s", out.RoundedQty, r.MaxQty)
			}
		}
		add("LOT_SIZE", ok, detail)
	}
	if out.RoundedPrice != "" && out.RoundedQty != "" {
		p, _ := ratFrom(out.RoundedPrice)
		q, _ := ratFrom(out.RoundedQty)
		n := p.Mul(p, q)
		out.Notional = n.FloatString(8)
		ok := true
		detail := "notional " + strings.TrimRight(strings.TrimRight(out.Notional, "0"), ".")
		if mn, okMin := ratFrom(r.MinNotional); okMin {
			if n.Cmp(mn) < 0 {
				ok, detail = false, fmt.Sprintf("%s below min notional %s", detail, r.MinNotional)
			}
		}
		if mx, okMax := ratFrom(r.MaxNotional); okMax && mx.Sign() > 0 {
			if n.Cmp(mx) > 0 {
				ok, detail = false, fmt.Sprintf("%s above max notional %s", detail, r.MaxNotional)
			}
		}
		add("NOTIONAL", ok, detail)
	}
	if len(out.Checks) > 0 {
		valid := true
		for _, c := range out.Checks {
			valid = valid && c.Pass
		}
		out.Valid = &valid
	}
	return out, nil
}

func newNovelRulesCmd(flags *rootFlags) *cobra.Command {
	var price, qty string

	cmd := &cobra.Command{
		Use:   "rules [symbol...]",
		Short: "Tick size, step size, min/max quantity, and min notional per symbol; rounds and validates a candidate price and quantity.",
		Long: "Flatten Binance exchangeInfo filters (PRICE_FILTER, LOT_SIZE, NOTIONAL or legacy MIN_NOTIONAL) into one row per symbol. " +
			"With --price and/or --qty (one symbol only), round down to the tick and step size with exact decimal math and report which filters the rounded order passes, so it is not rejected with a -1013 filter failure.",
		Example: strings.Trim(`
  binance-pp-cli rules BTCUSDT ETHUSDT
  binance-pp-cli rules BTCUSDT --price 67123.456 --qty 0.00012345 --agent
  binance-pp-cli rules SOLUSDT --select symbol,tick_size,step_size,min_notional`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "symbol=BTCUSDT"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "rules")
			}
			syms := normalizeSymbols(args)
			if len(syms) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one symbol is required, e.g. BTCUSDT"))
			}
			if (price != "" || qty != "") && len(syms) != 1 {
				return usageErr(fmt.Errorf("--price/--qty validate one symbol at a time; got %d", len(syms)))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			all, err := fetchRules(cmd.Context(), c, syms)
			if err != nil {
				return symbolsErr(cmd.Context(), c, cmd.OutOrStdout(), err, flags, syms)
			}
			rows := make([]orderCheck, 0, len(syms))
			for _, s := range syms {
				r, ok := all[s]
				if !ok {
					return notFoundErr(fmt.Errorf("symbol %s not found on Binance Spot", s))
				}
				oc, err := checkOrder(r, price, qty)
				if err != nil {
					return err
				}
				rows = append(rows, oc)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if len(rows) == 1 && (price != "" || qty != "") {
					return printJSONFiltered(cmd.OutOrStdout(), rows[0], flags)
				}
				return printJSONFiltered(cmd.OutOrStdout(), rows, flags)
			}
			items := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				items = append(items, map[string]any{"symbol": r.Symbol, "status": r.Status, "tick": r.TickSize, "step": r.StepSize, "min_qty": r.MinQty, "min_notional": r.MinNotional})
			}
			if err := printAutoTable(cmd.OutOrStdout(), items); err != nil {
				return err
			}
			for _, r := range rows {
				if r.Valid == nil {
					continue
				}
				fmt.Fprintf(cmd.OutOrStdout(), "\n%s price %s qty %s valid=%v\n", r.Symbol, r.RoundedPrice, r.RoundedQty, *r.Valid)
				for _, ch := range r.Checks {
					fmt.Fprintf(cmd.OutOrStdout(), "  %-12s pass=%v  %s\n", ch.Filter, ch.Pass, ch.Detail)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&price, "price", "", "Candidate limit price to round down to tickSize and check against PRICE_FILTER")
	cmd.Flags().StringVar(&qty, "qty", "", "Candidate base-asset quantity to round down to stepSize and check against LOT_SIZE")
	return cmd
}
