// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// accountDoc is the answer of GET /account.
type accountDoc struct {
	Plan                   string  `json:"plan"`
	PlanName               string  `json:"plan_name"`
	Credits                int     `json:"credits"`
	RenewsAt               *string `json:"renews_at"`
	CreditsRefillAt        *string `json:"credits_refill_at"`
	Products               int     `json:"products"`
	ProductLimit           int     `json:"product_limit"`
	FastestIntervalMinutes int     `json:"fastest_interval_minutes"`
	AlertCredits           int     `json:"alert_credits"`
	MonthlyCredits         int     `json:"monthly_credits"`
	HistoryDays            int     `json:"history_days"`
	APIRequestsUsed        *int    `json:"api_requests_used"`
	APIRequestsLimit       *int    `json:"api_requests_limit"`
	APIRequestsResetAt     *string `json:"api_requests_reset_at"`
	ManageURL              string  `json:"manage_url"`
}

type whatIf struct {
	Scenario       string   `json:"scenario"`
	MonthlyCredits *float64 `json:"monthly_credits"`
	Change         *float64 `json:"change"`
	RunwayDays     *int     `json:"runway_days"`
	Note           string   `json:"note,omitempty"`
}

type budgetView struct {
	Plan                 string   `json:"plan"`
	Credits              int      `json:"credits"`
	CreditsRefillAt      *string  `json:"credits_refill_at"`
	MonthlyCredits       int      `json:"monthly_credits"`
	DailyBurn            float64  `json:"daily_burn"`
	RunwayDays           *int     `json:"runway_days"`
	RunsOutBeforeRefill  *bool    `json:"runs_out_before_refill,omitempty"`
	ActiveProducts       int      `json:"active_products"`
	PausedProducts       int      `json:"paused_products"`
	Products             int      `json:"products"`
	ProductLimit         int      `json:"product_limit"`
	AlertCredits         int      `json:"alert_credits"`
	AlertsPerMonthBudget *int     `json:"alerts_affordable,omitempty"`
	FastestInterval      int      `json:"fastest_interval_minutes"`
	RequestsUsed         *int     `json:"api_requests_used"`
	RequestsLimit        *int     `json:"api_requests_limit"`
	RequestsLeft         *int     `json:"api_requests_left"`
	RequestsResetAt      *string  `json:"api_requests_reset_at"`
	WatchlistSource      string   `json:"watchlist_source"`
	ByInterval           []bucket `json:"by_interval"`
	WhatIf               []whatIf `json:"what_if,omitempty"`
	ManageURL            string   `json:"manage_url,omitempty"`
	Note                 string   `json:"note,omitempty"`
}

type bucket struct {
	IntervalMinutes int     `json:"interval_minutes"`
	Products        int     `json:"products"`
	MonthlyCredits  float64 `json:"monthly_credits"`
}

func runway(credits int, monthly float64) *int {
	if monthly <= 0 {
		return nil
	}
	d := int(float64(credits) / (monthly / 30))
	return &d
}

// buildBudget combines the account with the local watchlist. products may be
// empty: the account's own totals are used then.
func buildBudget(a accountDoc, products []productDoc, whatIfInterval int, remove []string) budgetView {
	v := budgetView{Plan: firstNonEmptyStr(a.PlanName, a.Plan), Credits: a.Credits, CreditsRefillAt: a.CreditsRefillAt,
		MonthlyCredits: a.MonthlyCredits, Products: a.Products, ProductLimit: a.ProductLimit, AlertCredits: a.AlertCredits,
		FastestInterval: a.FastestIntervalMinutes, RequestsUsed: a.APIRequestsUsed, RequestsLimit: a.APIRequestsLimit,
		RequestsResetAt: a.APIRequestsResetAt, ManageURL: a.ManageURL, ByInterval: []bucket{}}
	if a.APIRequestsUsed != nil && a.APIRequestsLimit != nil {
		left := *a.APIRequestsLimit - *a.APIRequestsUsed
		if left < 0 {
			left = 0
		}
		v.RequestsLeft = &left
	}
	monthly := float64(a.MonthlyCredits)
	buckets := map[int]*bucket{}
	removeSet := map[string]bool{}
	for _, id := range remove {
		removeSet[strings.ToUpper(strings.TrimSpace(id))] = true
	}
	removed := 0.0
	for _, p := range products {
		if p.paused() {
			v.PausedProducts++
			continue
		}
		v.ActiveProducts++
		per := checksPerMonth(p.IntervalMinutes)
		b := buckets[p.IntervalMinutes]
		if b == nil {
			b = &bucket{IntervalMinutes: p.IntervalMinutes}
			buckets[p.IntervalMinutes] = b
		}
		b.Products++
		b.MonthlyCredits = round2(b.MonthlyCredits + per)
		if removeSet[strings.ToUpper(p.ProductID)] || removeSet[strings.ToUpper(p.ASIN)] {
			removed += per
		}
	}
	for _, i := range asIntervals {
		if b := buckets[i]; b != nil {
			v.ByInterval = append(v.ByInterval, *b)
		}
	}
	if len(products) > 0 {
		v.WatchlistSource = "local watchlist"
	} else {
		v.WatchlistSource = "account totals"
		v.ActiveProducts = a.Products
		v.Note = "no local watchlist: the product count includes paused products, and per-interval detail and --what-if-remove need 'asin-pp-cli sync --resources products'"
	}
	v.DailyBurn = round2(monthly / 30)
	v.RunwayDays = runway(a.Credits, monthly)
	if v.RunwayDays != nil && a.CreditsRefillAt != nil {
		if t, ok := parseTime(*a.CreditsRefillAt); ok {
			daysToRefill := int(timeUntilDays(t))
			out := *v.RunwayDays < daysToRefill
			v.RunsOutBeforeRefill = &out
		}
	}
	if a.AlertCredits > 0 {
		n := a.Credits / a.AlertCredits
		v.AlertsPerMonthBudget = &n
	}
	if whatIfInterval > 0 {
		w := whatIf{Scenario: fmt.Sprintf("every active product checked every %d minutes", whatIfInterval)}
		if len(products) == 0 && a.Products > 0 {
			// The account total includes paused products, which an interval
			// change leaves paused: without the local watchlist the active
			// count, and so the estimate, is unknown.
			w.Note = "unknown without the local watchlist: the account product count includes paused products; run 'asin-pp-cli sync --resources products' first"
		} else {
			next := float64(v.ActiveProducts) * checksPerMonth(whatIfInterval)
			w.MonthlyCredits, w.Change, w.RunwayDays = f64(round2(next)), f64(round2(next-monthly)), runway(a.Credits, next)
			if a.FastestIntervalMinutes > 0 && whatIfInterval < a.FastestIntervalMinutes {
				w.Note = fmt.Sprintf("this plan's fastest interval is %d minutes", a.FastestIntervalMinutes)
			}
		}
		v.WhatIf = append(v.WhatIf, w)
	}
	if len(remove) > 0 {
		next := monthly - removed
		if next < 0 {
			next = 0
		}
		w := whatIf{Scenario: fmt.Sprintf("without %d listed product(s)", len(remove)), MonthlyCredits: f64(round2(next)),
			Change: f64(round2(-removed)), RunwayDays: runway(a.Credits, next)}
		if removed == 0 {
			w.Note = "none of the listed ids or ASINs is an active product in the local watchlist"
		}
		v.WhatIf = append(v.WhatIf, w)
	}
	return v
}

func newNovelBudgetCmd(flags *rootFlags) *cobra.Command {
	var flagWhatIfInterval int
	var flagWhatIfRemove []string

	cmd := &cobra.Command{
		Use:   "budget",
		Short: "Know what the watchlist costs per month, how long the credits last, and what an interval change would save.",
		Long: `Use this command for burn, runway and what-if costs. Do NOT use it for the raw
plan and quota document; use 'account' instead.

Reads GET /account (free, and not counted against the free plan's monthly
requests) and the local watchlist. Each scheduled check costs 1 credit, so a
product checked daily uses about 30 credits a month; runway_days is credits
divided by the daily burn. --what-if-interval prices every active product at
another interval (5, 30, 60, 360, 720 or 1440 minutes) and --what-if-remove
prices the watchlist without some products (ids or ASINs). Alert emails cost
alert_credits each on top.`,
		Example: strings.Trim(`
  asin-pp-cli budget
  asin-pp-cli budget --what-if-interval 1440 --agent
  asin-pp-cli budget --what-if-remove B09DFCB66S --json --select runway_days,what_if`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "budget")
			}
			if len(args) > 0 {
				return usageErr(fmt.Errorf("budget takes no arguments"))
			}
			if cmd.Flags().Changed("what-if-interval") && !validInterval(flagWhatIfInterval) {
				return usageErr(fmt.Errorf("invalid --what-if-interval %d: use 5, 30, 60, 360, 720 or 1440", flagWhatIfInterval))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workContext(cmd, flags)
			defer cancel()
			raw, err := c.GetNoCache(ctx, "/account", nil)
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var a accountDoc
			if err := json.Unmarshal(raw, &a); err != nil {
				return apiErr(fmt.Errorf("reading the account answer: %w", err))
			}
			var products []productDoc
			if db := asStoreIfPresent(ctx); db != nil {
				if products, err = localProducts(ctx, db); err != nil {
					return fmt.Errorf("reading the local watchlist: %w", err)
				}
			}
			v := buildBudget(a, products, flagWhatIfInterval, flagWhatIfRemove)
			if wantsHumanTable(cmd.OutOrStdout(), flags) && !flags.csv {
				w := cmd.OutOrStdout()
				rw := "no scheduled checks"
				if v.RunwayDays != nil {
					rw = strconv.Itoa(*v.RunwayDays) + " days"
				}
				fmt.Fprintf(w, "%s: %d credits, %d a month for %d active products (%.2f a day), runway %s\n", v.Plan, v.Credits, v.MonthlyCredits, v.ActiveProducts, v.DailyBurn, rw)
				if v.RequestsLeft != nil {
					fmt.Fprintf(w, "free-plan requests left this month: %d of %d\n", *v.RequestsLeft, *v.RequestsLimit)
				}
				for _, wi := range v.WhatIf {
					if wi.MonthlyCredits == nil || wi.Change == nil {
						fmt.Fprintf(w, "what if %s: unknown (%s)\n", wi.Scenario, wi.Note)
						continue
					}
					fmt.Fprintf(w, "what if %s: %.2f credits a month (%+.2f)\n", wi.Scenario, *wi.MonthlyCredits, *wi.Change)
				}
				if v.Note != "" {
					fmt.Fprintf(w, "note: %s\n", v.Note)
				}
			}
			rows := make([]map[string]any, 0, len(v.ByInterval))
			for _, b := range v.ByInterval {
				rows = append(rows, map[string]any{"interval_minutes": b.IntervalMinutes, "products": b.Products, "monthly_credits": b.MonthlyCredits})
			}
			return emitView(cmd, flags, v, rows, []string{"interval_minutes", "products", "monthly_credits"}, "")
		},
	}
	cmd.Flags().IntVar(&flagWhatIfInterval, "what-if-interval", 0, "Price every active product at this check interval in minutes (5, 30, 60, 360, 720, 1440)")
	cmd.Flags().StringSliceVar(&flagWhatIfRemove, "what-if-remove", nil, "Price the watchlist without these product ids or ASINs (comma-separated)")
	return cmd
}
