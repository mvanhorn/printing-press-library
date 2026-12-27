// Copyright 2026 mikesnowbie and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// Reads the unapproved and uncategorized queues plus recent history from the
// YNAB API on every call; suggestions are counted, not model-generated.

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// fullHistoryDate predates YNAB. The API returns only the last year when
// since_date is omitted, which would hide older items still waiting for review.
const fullHistoryDate = "2000-01-01"

type triageRow struct {
	ID                string  `json:"id"`
	Date              string  `json:"date"`
	Account           string  `json:"account"`
	Payee             string  `json:"payee"`
	Amount            float64 `json:"amount"`
	Reason            string  `json:"reason"`
	SuggestedCategory string  `json:"suggested_category,omitempty"`
	SuggestionBasis   string  `json:"suggestion_basis,omitempty"`
}

type triageGroup struct {
	Account      string      `json:"account"`
	Transactions []triageRow `json:"transactions"`
}

type triageResult struct {
	PlanID      string        `json:"plan_id"`
	HistoryFrom string        `json:"history_from"`
	Total       int           `json:"total"`
	Groups      []triageGroup `json:"groups"`
	Note        string        `json:"note,omitempty"`
}

// payeeCategoryCounts counts, per payee, how often each real category was used.
func payeeCategoryCounts(history []ynabTxn) map[string]map[string]int {
	out := map[string]map[string]int{}
	for _, t := range history {
		if t.Deleted || t.TransferID != "" || t.PayeeName == "" || len(t.Subs) > 0 {
			continue
		}
		cat := t.CategoryName
		if cat == "" || cat == "Uncategorized" || cat == "Split" || strings.HasPrefix(cat, "Inflow") {
			continue
		}
		if out[t.PayeeName] == nil {
			out[t.PayeeName] = map[string]int{}
		}
		out[t.PayeeName][cat]++
	}
	return out
}

// suggestFor returns the payee's most frequent category and a basis string.
func suggestFor(counts map[string]map[string]int, payee string) (string, string) {
	cats := counts[payee]
	if len(cats) == 0 {
		return "", ""
	}
	best, bestN, total := "", 0, 0
	names := make([]string, 0, len(cats))
	for n := range cats {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		total += cats[n]
		if cats[n] > bestN {
			best, bestN = n, cats[n]
		}
	}
	return best, fmt.Sprintf("%d of %d prior transactions", bestN, total)
}

// buildTriage merges the two queues (a row in both is listed once) and groups
// them by account with a suggestion per row. The count returned is every row
// waiting, including any that limit leaves out of the groups.
func buildTriage(unapproved, uncategorized, history []ynabTxn, accountFilter string, limit int) ([]triageGroup, int) {
	counts := payeeCategoryCounts(history)
	seen := map[string]*triageRow{}
	order := []string{}
	byAcct := map[string]string{}
	add := func(t ynabTxn, reason string) {
		if t.Deleted || (accountFilter != "" && t.AccountID != accountFilter && !strings.EqualFold(t.AccountName, accountFilter)) {
			return
		}
		if r, ok := seen[t.ID]; ok {
			if !strings.Contains(r.Reason, reason) {
				r.Reason += "+" + reason
			}
			return
		}
		cat, basis := suggestFor(counts, t.PayeeName)
		seen[t.ID] = &triageRow{ID: t.ID, Date: t.Date, Account: t.AccountName, Payee: t.PayeeName, Amount: milliToCurrency(t.Amount), Reason: reason, SuggestedCategory: cat, SuggestionBasis: basis}
		byAcct[t.ID] = t.AccountName
		order = append(order, t.ID)
	}
	for _, t := range unapproved {
		add(t, "unapproved")
	}
	for _, t := range uncategorized {
		add(t, "uncategorized")
	}
	sort.SliceStable(order, func(i, j int) bool { return seen[order[i]].Date > seen[order[j]].Date })
	waiting := len(order)
	if limit > 0 && len(order) > limit {
		order = order[:limit]
	}
	groups := map[string]*triageGroup{}
	names := []string{}
	for _, id := range order {
		a := byAcct[id]
		g := groups[a]
		if g == nil {
			g = &triageGroup{Account: a, Transactions: []triageRow{}}
			groups[a] = g
			names = append(names, a)
		}
		g.Transactions = append(g.Transactions, *seen[id])
	}
	sort.Strings(names)
	out := make([]triageGroup, 0, len(names))
	for _, n := range names {
		out = append(out, *groups[n])
	}
	return out, waiting
}

func newNovelTransactionsTriageCmd(flags *rootFlags) *cobra.Command {
	var flagPlan, flagAccount string
	var flagMonths, flagLimit int

	cmd := &cobra.Command{
		Use:   "triage",
		Short: "Unapproved and uncategorized transactions grouped by account, each with the payee's most frequent prior category.",
		Long: `Lists transactions waiting for review, grouped by account. A row is
unapproved, uncategorized, or both. Each row carries the category you have
used most often for that payee over the history window, with the counts
behind it. Suggestions are counts, not guesses, and nothing is changed.`,
		Example: "  ynab-pp-cli transactions triage --months 6 --agent",
		Annotations: map[string]string{
			"pp:data-source": "live",
			"mcp:read-only":  "true",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "transactions triage")
			}
			if flagMonths < 1 || flagMonths > 36 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--months must be between 1 and 36"))
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			plan := resolvePlanID(flagPlan)
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			path := replacePathParam("/plans/{plan_id}/transactions", "plan_id", plan)
			fetch := func(params map[string]string) ([]ynabTxn, error) {
				raw, err := c.GetWithHeadersNoCache(ctx, path, params, nil)
				if err != nil {
					return nil, err
				}
				var env struct {
					Data struct {
						Transactions []ynabTxn `json:"transactions"`
					} `json:"data"`
				}
				if err := json.Unmarshal(ynabAsEnvelope(raw), &env); err != nil {
					return nil, fmt.Errorf("parsing transactions response: %w", err)
				}
				return env.Data.Transactions, nil
			}
			unapproved, err := fetch(map[string]string{"type": "unapproved", "since_date": fullHistoryDate})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			uncategorized, err := fetch(map[string]string{"type": "uncategorized", "since_date": fullHistoryDate})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			from := time.Now().AddDate(0, -flagMonths, 0).Format("2006-01-02")
			history, err := fetch(map[string]string{"since_date": from})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			groups, total := buildTriage(unapproved, uncategorized, history, flagAccount, flagLimit)
			res := triageResult{PlanID: plan, HistoryFrom: from, Total: total, Groups: groups}
			if groups == nil {
				res.Groups = []triageGroup{}
			}
			if total == 0 {
				res.Note = "nothing to triage: no unapproved or uncategorized transactions"
			} else if flagLimit > 0 && total > flagLimit {
				res.Note = fmt.Sprintf("showing the newest %d of %d; raise --limit to see the rest", flagLimit, total)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), res, flags)
			}
			if total == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), res.Note)
				return nil
			}
			rows := []map[string]any{}
			for _, g := range res.Groups {
				for _, r := range g.Transactions {
					rows = append(rows, map[string]any{"date": r.Date, "account": g.Account, "payee": r.Payee, "amount": r.Amount, "reason": r.Reason, "suggested": r.SuggestedCategory})
				}
			}
			return printAutoTable(cmd.OutOrStdout(), rows)
		},
	}
	cmd.Flags().StringVar(&flagPlan, "plan", "last-used", `Plan (budget) ID, or "last-used" for the plan saved by "plans use" or else the most recently used plan`)
	cmd.Flags().StringVar(&flagAccount, "account", "", "Only this account (id or exact name)")
	cmd.Flags().IntVar(&flagMonths, "months", 6, "Months of history used to suggest a category per payee")
	cmd.Flags().IntVar(&flagLimit, "limit", 100, "Most transactions to list")
	return cmd
}
