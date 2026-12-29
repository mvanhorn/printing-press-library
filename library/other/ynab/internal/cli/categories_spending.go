// Copyright 2026 mikesnowbie and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// Reads YNAB's per-month category activity (which already includes split
// transactions), so it matches the Spending Breakdown without pulling raw
// transactions. --by payee is the one mode that reads transactions.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/other/ynab/internal/cliutil"
)

type ynabMonthCategory struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	CategoryGroupID   string `json:"category_group_id"`
	CategoryGroupName string `json:"category_group_name"`
	Internal          bool   `json:"internal"`
	Activity          int64  `json:"activity"`
	Deleted           bool   `json:"deleted"`
}

type ynabMonthDetail struct {
	Data struct {
		Month struct {
			Month      string              `json:"month"`
			Categories []ynabMonthCategory `json:"categories"`
		} `json:"month"`
	} `json:"data"`
}

type spendingRow struct {
	Key    string             `json:"key"`
	Group  string             `json:"group,omitempty"`
	Spent  float64            `json:"spent"`
	Months int                `json:"months,omitempty"`
	Trend  map[string]float64 `json:"monthly,omitempty"`
}

type spendingResult struct {
	PlanID        string        `json:"plan_id"`
	Since         string        `json:"since"`
	Until         string        `json:"until"`
	By            string        `json:"by"`
	MonthsRead    int           `json:"months_read"`
	TotalSpent    float64       `json:"total_spent"`
	Rows          []spendingRow `json:"rows"`
	FetchFailures []string      `json:"fetch_failures,omitempty"`
	Note          string        `json:"note,omitempty"`
}

// internalGroups hold transfers and card payments, not spending.
var internalGroups = map[string]bool{"Internal Master Category": true, "Credit Card Payments": true}

// monthStarts lists the first day of every month from since through until.
func monthStarts(since, until time.Time) []time.Time {
	cur := time.Date(since.Year(), since.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(until.Year(), until.Month(), 1, 0, 0, 0, 0, time.UTC)
	out := make([]time.Time, 0)
	for !cur.After(end) {
		out = append(out, cur)
		cur = cur.AddDate(0, 1, 0)
	}
	return out
}

func milliToCurrency(m int64) float64 { return float64(m) / 1000 }

// aggregateMonths folds month details into spending rows. Spending is the
// negated activity, so refunds reduce a category and inflows show as negative.
func aggregateMonths(details []ynabMonthDetail, by string, includeInternal bool) ([]spendingRow, float64) {
	type acc struct {
		name   string
		group  string
		milli  int64
		months map[string]int64
	}
	rows := map[string]*acc{}
	var total int64
	for _, d := range details {
		month := d.Data.Month.Month
		if len(month) >= 7 {
			month = month[:7]
		}
		for _, c := range d.Data.Month.Categories {
			if c.Deleted || c.Activity == 0 || (!includeInternal && (c.Internal || internalGroups[c.CategoryGroupName])) {
				continue
			}
			// Key by id: two groups can each hold a category with the same name.
			key, name := c.ID, c.Name
			if key == "" {
				key = c.CategoryGroupName + "/" + c.Name
			}
			switch by {
			case "group":
				key, name = c.CategoryGroupName, c.CategoryGroupName
			case "month":
				key, name = month, month
			}
			a := rows[key]
			if a == nil {
				a = &acc{name: name, group: c.CategoryGroupName, months: map[string]int64{}}
				rows[key] = a
			}
			a.milli -= c.Activity
			a.months[month] -= c.Activity
			total -= c.Activity
		}
	}
	out := make([]spendingRow, 0, len(rows))
	for _, a := range rows {
		r := spendingRow{Key: a.name, Spent: milliToCurrency(a.milli), Months: len(a.months)}
		if by == "category" {
			r.Group = a.group
		}
		if by == "category" || by == "group" {
			r.Trend = map[string]float64{}
			for m, v := range a.months {
				r.Trend[m] = milliToCurrency(v)
			}
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if by == "month" {
			return out[i].Key < out[j].Key
		}
		if out[i].Spent != out[j].Spent {
			return out[i].Spent > out[j].Spent
		}
		if out[i].Key != out[j].Key {
			return out[i].Key < out[j].Key
		}
		return out[i].Group < out[j].Group
	})
	return out, milliToCurrency(total)
}

// missingGroupNames reports whether any category came without its group name,
// which the API schema allows.
func missingGroupNames(details []ynabMonthDetail) bool {
	for _, d := range details {
		for _, c := range d.Data.Month.Categories {
			if c.CategoryGroupName == "" {
				return true
			}
		}
	}
	return false
}

// fillGroupNames names each unnamed group from the category list, falling back
// to the group id so unrelated groups are never merged.
func fillGroupNames(details []ynabMonthDetail, categories json.RawMessage) error {
	var env struct {
		Data struct {
			Groups []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"category_groups"`
		} `json:"data"`
	}
	if err := json.Unmarshal(ynabAsEnvelope(categories), &env); err != nil {
		return fmt.Errorf("parsing categories response: %w", err)
	}
	names := map[string]string{}
	for _, g := range env.Data.Groups {
		names[g.ID] = g.Name
	}
	for _, d := range details {
		for i := range d.Data.Month.Categories {
			c := &d.Data.Month.Categories[i]
			if c.CategoryGroupName != "" {
				continue
			}
			if c.CategoryGroupName = names[c.CategoryGroupID]; c.CategoryGroupName == "" {
				c.CategoryGroupName = c.CategoryGroupID
			}
		}
	}
	return nil
}

func newNovelCategoriesSpendingCmd(flags *rootFlags) *cobra.Command {
	var flagSince, flagUntil, flagBy, flagPlan string
	var flagMaxMonths int
	var flagIncludeInternal, flagTrend bool

	cmd := &cobra.Command{
		Use:   "spending",
		Short: "Split-aware spending totals by category over a date range, with an optional monthly trend or payee grouping.",
		Long: `Totals spending by category across whole calendar months, using YNAB's own
per-month category activity so split transactions and refunds are already
counted the way YNAB's Spending Breakdown counts them. --since and --until
select months, so a mid-month date includes that whole month.

--by category (default) groups by category, --by group by category group,
--by month gives one row per month, and --by payee sums raw transactions per
payee instead (one transactions read, subtransactions expanded).
Credit card payment and internal categories are left out unless
--include-internal is set. Payee mode also leaves out tracking accounts and,
unless --include-internal is set, income.

If some months cannot be read, the report prints and the command exits 6.
--allow-partial-failure accepts it.`,
		Example: "  ynab-pp-cli categories spending --since 2026-01-01 --until 2026-03-31 --by month --agent",
		Annotations: map[string]string{
			"pp:data-source": "live",
			"mcp:read-only":  "true",
			"pp:happy-args":  "--since=2026-01-01;--until=2026-01-31",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "categories spending")
			}
			by := strings.ToLower(strings.TrimSpace(flagBy))
			if by == "" {
				by = "category"
			}
			switch by {
			case "category", "group", "month", "payee":
			default:
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--by %q is not supported; use category, group, month or payee", flagBy))
			}
			now := time.Now().UTC()
			since := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
			until := now
			var err error
			if flagSince != "" {
				if since, err = time.Parse("2006-01-02", flagSince); err != nil {
					_ = cmd.Usage()
					return usageErr(fmt.Errorf("--since %q must be YYYY-MM-DD", flagSince))
				}
			}
			if flagUntil != "" {
				if until, err = time.Parse("2006-01-02", flagUntil); err != nil {
					_ = cmd.Usage()
					return usageErr(fmt.Errorf("--until %q must be YYYY-MM-DD", flagUntil))
				}
			}
			if until.Before(since) {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--until %s is before --since %s", until.Format("2006-01-02"), since.Format("2006-01-02")))
			}
			months := monthStarts(since, until)
			if len(months) > flagMaxMonths {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("range covers %d months; raise --max-months (now %d) to read more, mindful of YNAB's 200 requests per hour", len(months), flagMaxMonths))
			}

			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			plan := resolvePlanID(flagPlan)
			c, err := flags.newClient()
			if err != nil {
				return err
			}

			res := spendingResult{PlanID: plan, Since: since.Format("2006-01-02"), Until: until.Format("2006-01-02"), By: by}
			if by == "payee" {
				return runPayeeSpending(cmd, flags, c, ctx, plan, since, until, flagIncludeInternal, &res)
			}
			details := make([]ynabMonthDetail, 0, len(months))
			for _, m := range months {
				path := replacePathParam("/plans/{plan_id}/months/{month}", "plan_id", plan)
				path = replacePathParam(path, "month", m.Format("2006-01-02"))
				raw, gerr := c.GetWithHeadersNoCache(ctx, path, nil, nil)
				if gerr != nil {
					if len(months) == 1 {
						return classifyAPIError(cmd.OutOrStdout(), gerr, flags)
					}
					res.FetchFailures = append(res.FetchFailures, fmt.Sprintf("%s: %v", m.Format("2006-01"), gerr))
					continue
				}
				var d ynabMonthDetail
				if uerr := json.Unmarshal(ynabAsEnvelope(raw), &d); uerr != nil {
					res.FetchFailures = append(res.FetchFailures, fmt.Sprintf("%s: unreadable response", m.Format("2006-01")))
					continue
				}
				details = append(details, d)
			}
			if len(res.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d month reads failed; totals cover the remaining %d\n", len(res.FetchFailures), len(months), len(details))
			}
			if len(details) == 0 && len(months) > 0 {
				return fmt.Errorf("no month could be read: %s", strings.Join(res.FetchFailures, "; "))
			}
			if missingGroupNames(details) {
				path := replacePathParam("/plans/{plan_id}/categories", "plan_id", plan)
				raw, gerr := c.GetWithHeadersNoCache(ctx, path, nil, nil)
				if gerr != nil {
					return classifyAPIError(cmd.OutOrStdout(), gerr, flags)
				}
				if ferr := fillGroupNames(details, raw); ferr != nil {
					return ferr
				}
			}
			res.MonthsRead = len(details)
			res.Rows, res.TotalSpent = aggregateMonths(details, by, flagIncludeInternal)
			if !flagTrend {
				for i := range res.Rows {
					res.Rows[i].Trend = nil
				}
			}
			if len(res.Rows) == 0 {
				res.Note = "no category activity in the selected months"
			}
			if err := emitSpending(cmd, flags, res); err != nil {
				return err
			}
			return spendingPartialErr(flags, len(res.FetchFailures), len(months))
		},
	}
	cmd.Flags().StringVar(&flagSince, "since", "", "First day of the range, YYYY-MM-DD (default: first of this month); the whole month is included")
	cmd.Flags().StringVar(&flagUntil, "until", "", "Last day of the range, YYYY-MM-DD (default: today); the whole month is included")
	cmd.Flags().StringVar(&flagBy, "by", "category", "Grouping: category, group, month or payee")
	cmd.Flags().StringVar(&flagPlan, "plan", "last-used", `Plan (budget) ID, or "last-used" for the plan saved by "plans use" or else the most recently used plan`)
	cmd.Flags().IntVar(&flagMaxMonths, "max-months", 24, "Most calendar months to read in one call (each month is one API request)")
	cmd.Flags().BoolVar(&flagIncludeInternal, "include-internal", false, "Include credit card payment and internal categories")
	cmd.Flags().BoolVar(&flagTrend, "trend", false, "Add a per-month breakdown to each category or group row")
	return cmd
}

// spendingPartialErr fails a report that is missing months, after it has been
// printed, so a script cannot take an incomplete total as complete.
func spendingPartialErr(flags *rootFlags, failed, months int) error {
	if failed == 0 || flags.allowPartialFailure {
		return nil
	}
	return partialFailureErr(fmt.Errorf("%d of %d month reads failed; totals are incomplete (--allow-partial-failure accepts them)", failed, months))
}

func emitSpending(cmd *cobra.Command, flags *rootFlags, res spendingResult) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), res, flags)
	}
	if len(res.Rows) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "No spending found in the selected range.")
		return nil
	}
	rows := make([]map[string]any, 0, len(res.Rows))
	for _, r := range res.Rows {
		row := map[string]any{"name": r.Key, "spent": r.Spent}
		if res.By == "category" {
			row["group"] = r.Group
		}
		rows = append(rows, row)
	}
	if err := printAutoTable(cmd.OutOrStdout(), rows); err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Total spent: %.2f across %d month(s)\n", res.TotalSpent, res.MonthsRead)
	return nil
}

// runPayeeSpending sums transactions per payee, expanding splits. Transfers
// between on-budget accounts and uncategorized transfers are skipped.
func runPayeeSpending(cmd *cobra.Command, flags *rootFlags, c interface {
	GetWithHeadersNoCache(ctx context.Context, path string, params map[string]string, headers map[string]string) (json.RawMessage, error)
}, ctx context.Context, plan string, since, until time.Time, includeInternal bool, res *spendingResult) error {
	if cliutil.IsDogfoodEnv() {
		// a one-month window keeps the live matrix inside its per-command timeout
		since = time.Date(until.Year(), until.Month(), 1, 0, 0, 0, 0, time.UTC)
	}
	path := replacePathParam("/plans/{plan_id}/transactions", "plan_id", plan)
	raw, err := c.GetWithHeadersNoCache(ctx, path, map[string]string{"since_date": since.Format("2006-01-02")}, nil)
	if err != nil {
		return classifyAPIError(cmd.OutOrStdout(), err, flags)
	}
	var env struct {
		Data struct {
			Transactions []ynabTxn `json:"transactions"`
		} `json:"data"`
	}
	if err := json.Unmarshal(ynabAsEnvelope(raw), &env); err != nil {
		return fmt.Errorf("parsing transactions response: %w", err)
	}
	accountsPath := replacePathParam("/plans/{plan_id}/accounts", "plan_id", plan)
	rawAccounts, err := c.GetWithHeadersNoCache(ctx, accountsPath, nil, nil)
	if err != nil {
		return classifyAPIError(cmd.OutOrStdout(), err, flags)
	}
	offBudget, err := offBudgetAccounts(rawAccounts)
	if err != nil {
		return err
	}
	res.Rows, res.TotalSpent = aggregatePayees(env.Data.Transactions, since, until, offBudget, includeInternal)
	res.MonthsRead = 0
	if len(res.Rows) == 0 {
		res.Note = "no spending transactions in the selected range"
	}
	return emitSpending(cmd, flags, *res)
}
