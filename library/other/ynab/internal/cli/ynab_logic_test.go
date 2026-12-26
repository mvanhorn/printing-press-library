// Copyright 2026 mikesnowbie and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/other/ynab/internal/cliutil/testenv"
)

func monthWith(month string, cats ...[3]any) ynabMonthDetail {
	var d ynabMonthDetail
	d.Data.Month.Month = month
	for _, c := range cats {
		d.Data.Month.Categories = append(d.Data.Month.Categories, ynabMonthCategory{Name: c[0].(string), CategoryGroupName: c[1].(string), Activity: c[2].(int64)})
	}
	return d
}

func TestMonthStarts(t *testing.T) {
	got := monthStarts(time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC), time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC))
	if len(got) != 3 || got[0].Month() != time.January || got[2].Month() != time.March {
		t.Fatalf("monthStarts = %v, want Jan..Mar", got)
	}
	if n := len(monthStarts(time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 5, 31, 0, 0, 0, 0, time.UTC))); n != 1 {
		t.Fatalf("single month = %d, want 1", n)
	}
}

func TestAggregateMonthsByCategory(t *testing.T) {
	d := []ynabMonthDetail{
		monthWith("2026-01-01", [3]any{"Alpha", "Fixed", int64(-50000)}, [3]any{"Beta", "Fun", int64(-10000)}, [3]any{"Card", "Credit Card Payments", int64(-90000)}),
		monthWith("2026-02-01", [3]any{"Alpha", "Fixed", int64(-30000)}, [3]any{"Beta", "Fun", int64(2500)}),
	}
	rows, total := aggregateMonths(d, "category", false)
	if len(rows) != 2 || rows[0].Key != "Alpha" || rows[0].Spent != 80 {
		t.Fatalf("rows = %+v, want Alpha 80 first", rows)
	}
	if rows[1].Spent != 7.5 {
		t.Fatalf("Beta spent = %v, want 7.5 (refund nets against spend)", rows[1].Spent)
	}
	if total != 87.5 {
		t.Fatalf("total = %v, want 87.5 with credit card payments excluded", total)
	}
	_, withInternal := aggregateMonths(d, "category", true)
	if withInternal != 177.5 {
		t.Fatalf("total with internal = %v, want 177.5", withInternal)
	}
}

func TestAggregateMonthsByMonthAndEmpty(t *testing.T) {
	d := []ynabMonthDetail{
		monthWith("2026-02-01", [3]any{"A", "G", int64(-1000)}),
		monthWith("2026-01-01", [3]any{"A", "G", int64(-2000)}),
	}
	rows, _ := aggregateMonths(d, "month", false)
	if len(rows) != 2 || rows[0].Key != "2026-01" {
		t.Fatalf("by month rows = %+v, want sorted ascending", rows)
	}
	rows, total := aggregateMonths(nil, "category", false)
	if rows == nil || len(rows) != 0 || total != 0 {
		t.Fatalf("empty input = %v, %v; want empty non-nil slice and 0", rows, total)
	}
}

func TestAggregatePayeesExpandsSplitsAndSkipsTransfers(t *testing.T) {
	since := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	until := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	txns := []ynabTxn{
		{Date: "2026-01-05", Amount: -20000, PayeeName: "Shop"},
		{Date: "2026-01-06", Amount: -30000, PayeeName: "Split Store", Subs: []ynabSubtxn{{Amount: -10000}, {Amount: -20000, PayeeName: "Other"}}},
		{Date: "2026-01-07", Amount: -99000, PayeeName: "Xfer", TransferID: "acct"},
		{Date: "2026-02-07", Amount: -5000, PayeeName: "Late"},
		{Date: "2026-01-08", Amount: -1000, PayeeName: "Gone", Deleted: true},
	}
	rows, total := aggregatePayees(txns, since, until, nil, false)
	if total != 50 {
		t.Fatalf("total = %v, want 50", total)
	}
	got := map[string]float64{}
	for _, r := range rows {
		got[r.Key] = r.Spent
	}
	if got["Shop"] != 20 || got["Split Store"] != 10 || got["Other"] != 20 {
		t.Fatalf("payee sums = %v", got)
	}
	if _, bad := got["Xfer"]; bad {
		t.Fatalf("transfer counted: %v", got)
	}
}

func TestTriageSuggestsMostFrequentCategory(t *testing.T) {
	history := []ynabTxn{
		{PayeeName: "Shop", CategoryName: "Groceries"}, {PayeeName: "Shop", CategoryName: "Groceries"},
		{PayeeName: "Shop", CategoryName: "Fun"}, {PayeeName: "Shop", CategoryName: "Uncategorized"},
	}
	un := []ynabTxn{{ID: "1", Date: "2026-01-02", PayeeName: "Shop", AccountName: "Acct A", Amount: -1000}}
	uncat := []ynabTxn{{ID: "1", Date: "2026-01-02", PayeeName: "Shop", AccountName: "Acct A", Amount: -1000}, {ID: "2", Date: "2026-01-03", PayeeName: "Nobody", AccountName: "Acct B"}}
	groups, total := buildTriage(un, uncat, history, "", 0)
	if total != 2 || len(groups) != 2 {
		t.Fatalf("total=%d groups=%d, want 2 and 2", total, len(groups))
	}
	r := groups[0].Transactions[0]
	if r.SuggestedCategory != "Groceries" || r.SuggestionBasis != "2 of 3 prior transactions" || r.Reason != "unapproved+uncategorized" {
		t.Fatalf("row = %+v", r)
	}
	if groups[1].Transactions[0].SuggestedCategory != "" {
		t.Fatalf("payee with no history got a suggestion: %+v", groups[1].Transactions[0])
	}
}

func TestTriageEmptyAndFilter(t *testing.T) {
	groups, total := buildTriage(nil, nil, nil, "", 10)
	if total != 0 || len(groups) != 0 {
		t.Fatalf("empty = %v, %d", groups, total)
	}
	un := []ynabTxn{{ID: "1", AccountName: "A"}, {ID: "2", AccountName: "B"}}
	if _, n := buildTriage(un, nil, nil, "B", 0); n != 1 {
		t.Fatalf("account filter kept %d, want 1", n)
	}
}

func TestEnvelopeNormalization(t *testing.T) {
	for _, in := range []string{`{"data":{"x":1}}`, `{"x":1}`} {
		var out struct {
			Data struct {
				X int `json:"x"`
			} `json:"data"`
		}
		if err := json.Unmarshal(ynabAsEnvelope(json.RawMessage(in)), &out); err != nil || out.Data.X != 1 {
			t.Fatalf("%s -> %+v, %v", in, out, err)
		}
	}
}

// TestStoredPlanFollowsRelocatedHome keeps `plans use` inside the directory
// that YNAB_HOME points at, so a relocated run never touches the real config.
func TestStoredPlanFollowsRelocatedHome(t *testing.T) {
	testenv.Isolate(t)
	home := t.TempDir()
	t.Setenv("YNAB_CONFIG_DIR", "")
	t.Setenv("YNAB_HOME", home)
	path, err := writeStoredPlanID("example-plan-id")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, "config", "default-plan.json"); path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
	if got := resolvePlanID("last-used"); got != "example-plan-id" {
		t.Fatalf("resolvePlanID = %q, want the stored id", got)
	}
}

// TestHandWrittenCommandsDeclareLiveSource keeps --agent envelopes from
// labelling a live fetch as local data.
func TestHandWrittenCommandsDeclareLiveSource(t *testing.T) {
	testenv.Isolate(t)
	root := RootCmd()
	for _, path := range [][]string{
		{"accounts", "reconcile"}, {"categories", "spending"}, {"export", "balances"},
		{"payees", "profile"}, {"plans", "use"}, {"transactions", "triage"},
	} {
		cmd, _, err := root.Find(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := cmd.Annotations["pp:data-source"]; got != "live" {
			t.Errorf("%s pp:data-source = %q, want live", cmd.CommandPath(), got)
		}
	}
}

func TestAggregateMonthsKeepsSameNamedCategoriesApart(t *testing.T) {
	d := monthWith("2026-01-01", [3]any{"Other", "Fixed", int64(-1000)}, [3]any{"Other", "Fun", int64(-2000)})
	d.Data.Month.Categories[0].ID = "c1"
	d.Data.Month.Categories[1].ID = "c2"
	rows, _ := aggregateMonths([]ynabMonthDetail{d}, "category", false)
	if len(rows) != 2 || rows[0].Group != "Fun" || rows[0].Spent != 2 || rows[1].Key != "Other" || rows[1].Spent != 1 {
		t.Fatalf("rows = %+v, want two separate Other rows", rows)
	}
}

func TestAggregatePayeesSkipsIncomeAndTrackingAccounts(t *testing.T) {
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	txns := []ynabTxn{
		{Date: "2026-01-05", Amount: 3000000, PayeeName: "Employer", CategoryName: "Inflow: Ready to Assign"},
		{Date: "2026-01-05", Amount: 500000, PayeeName: "Uncategorized Deposit"},
		{Date: "2026-01-05", Amount: -100000, PayeeName: "Shop", CategoryName: "Groceries"},
		{Date: "2026-01-05", Amount: 10000, PayeeName: "Shop", CategoryName: "Groceries"},
		{Date: "2026-01-05", Amount: -70000, PayeeName: "Market Loss", AccountID: "track"},
	}
	rows, total := aggregatePayees(txns, day, day, map[string]bool{"track": true}, false)
	if len(rows) != 1 || rows[0].Key != "Shop" || rows[0].Spent != 90 || total != 90 {
		t.Fatalf("rows = %+v total = %v, want Shop 90 net of its refund", rows, total)
	}
}

func TestOffBudgetAccounts(t *testing.T) {
	got, err := offBudgetAccounts(json.RawMessage(`{"accounts":[{"id":"a","on_budget":true},{"id":"b","on_budget":false}]}`))
	if err != nil || len(got) != 1 || !got["b"] {
		t.Fatalf("offBudgetAccounts = %v, %v; want only b", got, err)
	}
}

func TestSpendingPartialErr(t *testing.T) {
	if err := spendingPartialErr(&rootFlags{}, 0, 2); err != nil {
		t.Fatalf("complete report returned %v", err)
	}
	if err := spendingPartialErr(&rootFlags{}, 1, 2); ExitCode(err) != 6 {
		t.Fatalf("incomplete report exit = %d, want 6", ExitCode(err))
	}
	if err := spendingPartialErr(&rootFlags{allowPartialFailure: true}, 1, 2); err != nil {
		t.Fatalf("--allow-partial-failure returned %v", err)
	}
}

func TestBuildTriageCountsRowsBeyondLimit(t *testing.T) {
	txns := []ynabTxn{{ID: "1", Date: "2024-01-01", AccountName: "A"}, {ID: "2", Date: "2026-01-01", AccountName: "A"}}
	groups, total := buildTriage(txns, nil, nil, "", 1)
	if total != 2 || len(groups) != 1 || len(groups[0].Transactions) != 1 || groups[0].Transactions[0].ID != "2" {
		t.Fatalf("groups = %+v total = %d, want newest row and a total of 2", groups, total)
	}
}

func TestFillGroupNames(t *testing.T) {
	d := []ynabMonthDetail{monthWith("2026-01-01", [3]any{"A", "", int64(-1000)}, [3]any{"B", "", int64(-2000)}, [3]any{"Card", "", int64(-4000)})}
	cats := d[0].Data.Month.Categories
	cats[0].CategoryGroupID, cats[1].CategoryGroupID, cats[2].CategoryGroupID = "g1", "g2", "g3"
	if !missingGroupNames(d) {
		t.Fatal("missing names not detected")
	}
	if err := fillGroupNames(d, json.RawMessage(`{"category_groups":[{"id":"g1","name":"Fixed"},{"id":"g3","name":"Credit Card Payments"}]}`)); err != nil {
		t.Fatal(err)
	}
	rows, total := aggregateMonths(d, "group", false)
	if len(rows) != 2 || rows[0].Key != "g2" || rows[1].Key != "Fixed" || total != 3 {
		t.Fatalf("rows = %+v total = %v, want g2 and Fixed with card payments excluded", rows, total)
	}
}

func TestAggregateMonthsSkipsInternalFlag(t *testing.T) {
	d := monthWith("2026-01-01", [3]any{"Hidden", "Renamed Group", int64(-1000)})
	d.Data.Month.Categories[0].Internal = true
	if _, total := aggregateMonths([]ynabMonthDetail{d}, "category", false); total != 0 {
		t.Fatalf("total = %v, want internal category excluded", total)
	}
}
