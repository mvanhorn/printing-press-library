// Copyright 2026 mikesnowbie and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// offBudgetAccounts returns the ids of tracking accounts, whose activity is
// not budget spending.
func offBudgetAccounts(raw json.RawMessage) (map[string]bool, error) {
	var env struct {
		Data struct {
			Accounts []struct {
				ID       string `json:"id"`
				OnBudget bool   `json:"on_budget"`
			} `json:"accounts"`
		} `json:"data"`
	}
	if err := json.Unmarshal(ynabAsEnvelope(raw), &env); err != nil {
		return nil, fmt.Errorf("parsing accounts response: %w", err)
	}
	out := map[string]bool{}
	for _, a := range env.Data.Accounts {
		if !a.OnBudget {
			out[a.ID] = true
		}
	}
	return out, nil
}

// isIncome reports money coming in rather than spending: YNAB's inflow
// category, or a positive amount with no category. A categorized refund is not
// income, so it still reduces spending.
func isIncome(category string, amount int64) bool {
	if strings.HasPrefix(category, "Inflow:") {
		return true
	}
	return amount > 0 && (category == "" || category == "Uncategorized")
}

type ynabSubtxn struct {
	Amount       int64  `json:"amount"`
	PayeeName    string `json:"payee_name"`
	CategoryName string `json:"category_name"`
	TransferID   string `json:"transfer_account_id"`
	Deleted      bool   `json:"deleted"`
}

type ynabTxn struct {
	ID           string       `json:"id"`
	Date         string       `json:"date"`
	Amount       int64        `json:"amount"`
	PayeeName    string       `json:"payee_name"`
	CategoryName string       `json:"category_name"`
	AccountID    string       `json:"account_id"`
	AccountName  string       `json:"account_name"`
	Approved     bool         `json:"approved"`
	Deleted      bool         `json:"deleted"`
	TransferID   string       `json:"transfer_account_id"`
	Subs         []ynabSubtxn `json:"subtransactions"`
}

// aggregatePayees totals outflow per payee between since and until
// (inclusive), expanding splits and skipping transfers, deleted rows, tracking
// accounts and, unless includeInternal is set, income.
func aggregatePayees(txns []ynabTxn, since, until time.Time, offBudget map[string]bool, includeInternal bool) ([]spendingRow, float64) {
	sums := map[string]int64{}
	var total int64
	add := func(payee string, amount int64) {
		if payee == "" {
			payee = "(no payee)"
		}
		sums[payee] -= amount
		total -= amount
	}
	for _, t := range txns {
		if t.Deleted || t.TransferID != "" || offBudget[t.AccountID] {
			continue
		}
		d, err := time.Parse("2006-01-02", t.Date)
		if err != nil || d.Before(since) || d.After(until) {
			continue
		}
		if len(t.Subs) == 0 {
			if !includeInternal && isIncome(t.CategoryName, t.Amount) {
				continue
			}
			add(t.PayeeName, t.Amount)
			continue
		}
		for _, s := range t.Subs {
			if s.Deleted || s.TransferID != "" || (!includeInternal && isIncome(s.CategoryName, s.Amount)) {
				continue
			}
			p := s.PayeeName
			if p == "" {
				p = t.PayeeName
			}
			add(p, s.Amount)
		}
	}
	out := make([]spendingRow, 0, len(sums))
	for k, v := range sums {
		out = append(out, spendingRow{Key: k, Spent: milliToCurrency(v)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Spent != out[j].Spent {
			return out[i].Spent > out[j].Spent
		}
		return out[i].Key < out[j].Key
	})
	return out, milliToCurrency(total)
}
