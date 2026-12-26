// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"reflect"
	"testing"
	"time"
)

func f64(v float64) *float64 { return &v }

func posting(typ string, budgetMax, avg float64, bids int, verified bool) flProject {
	p := flProject{ID: 1, Title: "t", Type: typ, TimeSubmitted: 1000,
		Currency:  flCurrency{Code: "USD", ExchangeRate: 1},
		Budget:    flBudget{Minimum: f64(30), Maximum: f64(budgetMax)},
		BidStats:  flBidStats{BidCount: bids},
		OwnerInfo: &flOwnerInfo{}}
	if bids > 0 {
		p.BidStats.BidAvg = f64(avg)
	}
	p.OwnerInfo.Status.PaymentVerified = verified
	return p
}

func TestPassRule(t *testing.T) {
	rule := passRule{Type: "fixed", MaxBudgetUSD: 750, AvgShare: 0.65, ShareMinUSD: 60, ShareMaxUSD: 250, PaymentVerified: true}
	now := time.Unix(1000+10*60, 0)
	cases := []struct {
		name string
		p    flProject
		want []string
	}{
		{"passes", posting("fixed", 250, 200, 40, true), []string{}},
		{"bid count is ignored", posting("fixed", 250, 200, 400, true), []string{}},
		{"hourly", posting("hourly", 250, 200, 4, true), []string{"type"}},
		{"budget too high", posting("fixed", 1500, 200, 4, true), []string{"max_budget_usd"}},
		{"share too low", posting("fixed", 250, 50, 4, true), []string{"share_min_usd"}},
		{"share too high", posting("fixed", 750, 500, 4, true), []string{"share_max_usd"}},
		{"no bids yet", posting("fixed", 250, 0, 0, true), []string{"avg_share_no_bids_yet"}},
		{"unverified", posting("fixed", 250, 200, 4, false), []string{"payment_verified"}},
	}
	for _, tc := range cases {
		v := viewOf(tc.p, now, false)
		if got := rule.evaluate(&v); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: failed checks = %v, want %v", tc.name, got, tc.want)
		}
		if v.AgeMinutes != 10 {
			t.Errorf("%s: age = %d, want 10", tc.name, v.AgeMinutes)
		}
	}
}

func TestBudgetIsComparedInUSD(t *testing.T) {
	p := posting("fixed", 37500, 17000, 5, true)
	p.Currency = flCurrency{Code: "INR", ExchangeRate: 0.010768}
	v := viewOf(p, time.Unix(1000, 0), false)
	if v.BudgetMaxUSD == nil || *v.BudgetMaxUSD != 403.8 {
		t.Fatalf("budget_max_usd = %v, want 403.8", v.BudgetMaxUSD)
	}
	if got := (passRule{MaxBudgetUSD: 750}).evaluate(&v); len(got) != 0 {
		t.Errorf("INR budget under 750 USD failed: %v", got)
	}
}

func TestPreferredOnlyFailsOpenToAll(t *testing.T) {
	p := posting("fixed", 250, 200, 4, true)
	p.Upgrades.PFOnly = true
	v := viewOf(p, time.Unix(1000, 0), false)
	if got := (passRule{OpenToAll: true}).evaluate(&v); !reflect.DeepEqual(got, []string{"open_to_all"}) {
		t.Errorf("got %v", got)
	}
}

func TestMedian(t *testing.T) {
	if m := median([]float64{1, 2, 3, 10}); m != 2.5 {
		t.Errorf("median = %v", m)
	}
	if m := median(nil); m != 0 {
		t.Errorf("median of nothing = %v", m)
	}
}
