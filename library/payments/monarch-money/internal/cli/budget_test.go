package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeCall struct {
	op    string
	input map[string]any
}

// fakeMonarchData answers every operation with data[op] and records each call.
func fakeMonarchData(t *testing.T, data map[string]map[string]any) *[]fakeCall {
	t.Helper()
	seq := map[string][]map[string]any{}
	for op, d := range data {
		seq[op] = []map[string]any{d}
	}
	return fakeMonarchSeq(t, seq)
}

// fakeMonarchSeq answers each call to an operation with its next response, repeating the last one.
func fakeMonarchSeq(t *testing.T, data map[string][]map[string]any) *[]fakeCall {
	t.Helper()
	var calls []fakeCall
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req gqlRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		calls = append(calls, fakeCall{req.OperationName, asMap(req.Variables["input"])})
		var resp map[string]any
		if q := data[req.OperationName]; len(q) > 0 {
			resp = q[0]
			if len(q) > 1 {
				data[req.OperationName] = q[1:]
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": resp})
	}))
	t.Cleanup(srv.Close)
	old := graphqlURL
	graphqlURL = srv.URL
	t.Cleanup(func() { graphqlURL = old })
	t.Setenv("MONARCH_TOKEN", "test")
	return &calls
}

func runCmd(t *testing.T, cmd interface {
	SetArgs([]string)
	Execute() error
}, args ...string) error {
	t.Helper()
	cmd.SetArgs(args)
	return cmd.Execute()
}

func ops(calls []fakeCall) string {
	names := []string{}
	for _, c := range calls {
		names = append(names, c.op)
	}
	return strings.Join(names, ",")
}

func budgetRow(amount float64) map[string]any {
	return map[string]any{"budgetData": map[string]any{"monthlyAmountsByCategory": []any{
		map[string]any{"category": map[string]any{"id": "c1"}, "monthlyAmounts": []any{
			map[string]any{"month": "2026-12-01", "plannedCashFlowAmount": amount},
		}},
	}}}
}

func TestBudgetSet(t *testing.T) {
	calls := fakeMonarchData(t, nil)
	if err := runCmd(t, newBudgetSetCmd(), "c1", "--month", "2026-12", "--amount", "29"); err != nil || len(*calls) != 0 {
		t.Fatalf("dry-run: err %v, requests %v", err, ops(*calls))
	}

	calls = fakeMonarchData(t, map[string]map[string]any{"GetCategoryBudget": budgetRow(0)})
	err := runCmd(t, newBudgetSetCmd(), "missing", "--month", "2026-12", "--amount", "29", "--yes")
	if err == nil || !strings.Contains(err.Error(), "no budget row") || ops(*calls) != "GetCategoryBudget" {
		t.Fatalf("unknown category: err %v, requests %v", err, ops(*calls))
	}

	calls = fakeMonarchData(t, map[string]map[string]any{"GetCategoryBudget": budgetRow(29)})
	if err := runCmd(t, newBudgetSetCmd(), "c1", "--month", "2026-12-15", "--amount", "29", "--yes"); err != nil {
		t.Fatal(err)
	}
	if ops(*calls) != "GetCategoryBudget,Common_UpdateBudgetItem,GetCategoryBudget" || (*calls)[1].input["startDate"] != "2026-12-01" {
		t.Fatalf("write: requests %v, input %v", ops(*calls), (*calls)[1].input)
	}

	noRow := map[string]any{"budgetData": map[string]any{"monthlyAmountsByCategory": []any{}}}
	calls = fakeMonarchSeq(t, map[string][]map[string]any{"GetCategoryBudget": {budgetRow(5), noRow}})
	err = runCmd(t, newBudgetSetCmd(), "c1", "--month", "2026-12", "--amount", "0", "--yes")
	if err == nil || !strings.Contains(err.Error(), "reading it back found no budget row") || ops(*calls) != "GetCategoryBudget,Common_UpdateBudgetItem,GetCategoryBudget" {
		t.Fatalf("missing row on read-back: err %v, requests %v", err, ops(*calls))
	}

	fakeMonarchData(t, map[string]map[string]any{"GetCategoryBudget": budgetRow(10)})
	if err := runCmd(t, newBudgetSetCmd(), "c1", "--month", "2026-12", "--amount", "29", "--yes"); err == nil || !strings.Contains(err.Error(), "instead of") {
		t.Fatalf("read-back mismatch: err %v", err)
	}
}

func TestCategoryCreateRefusesDuplicate(t *testing.T) {
	calls := fakeMonarchData(t, map[string]map[string]any{"GetCategories": {"categories": []any{
		map[string]any{"id": "c1", "name": "Best Buy Payment Plans", "group": map[string]any{"id": "g1"}},
	}}})
	err := runCmd(t, newCategoryCreateCmd(), "--group-id", "g1", "--name", "best buy payment plans", "--yes")
	if err == nil || !strings.Contains(err.Error(), "already exists") || ops(*calls) != "GetCategories" {
		t.Fatalf("err %v, requests %v", err, ops(*calls))
	}
}

func TestCategoryCreateChecksGroups(t *testing.T) {
	cats := map[string]any{"categories": []any{}, "categoryGroups": []any{map[string]any{"id": "empty"}}}
	created := map[string]any{"createCategory": map[string]any{"category": map[string]any{"id": "c9"}}}
	calls := fakeMonarchData(t, map[string]map[string]any{"GetCategories": cats, "Web_CreateCategory": created,
		"GetCategoryDetail": {"category": map[string]any{"id": "c9"}}})
	if err := runCmd(t, newCategoryCreateCmd(), "--group-id", "empty", "--name", "First", "--yes"); err != nil {
		t.Fatal(err)
	}
	if ops(*calls) != "GetCategories,Web_CreateCategory,GetCategoryDetail" {
		t.Fatalf("requests %v", ops(*calls))
	}

	calls = fakeMonarchData(t, map[string]map[string]any{"GetCategories": cats})
	if err := runCmd(t, newCategoryCreateCmd(), "--group-id", "nope", "--name", "First", "--yes"); err == nil || !strings.Contains(err.Error(), "not found") || ops(*calls) != "GetCategories" {
		t.Fatalf("unknown group: err %v, requests %v", err, ops(*calls))
	}
}

func TestCategoryRolloverKeepsCategoryFields(t *testing.T) {
	cat := map[string]any{"id": "c1", "name": "Books & Toys", "icon": "📚", "group": map[string]any{"id": "g1"},
		"excludeFromBudget": false, "budgetVariability": "flexible",
		"rolloverPeriod": map[string]any{"startMonth": "2026-08-01"}}
	calls := fakeMonarchData(t, map[string]map[string]any{"GetCategoryDetail": {"category": cat}})
	if err := runCmd(t, newCategoryRolloverCmd(), "c1", "--start", "2026-08", "--yes"); err != nil {
		t.Fatal(err)
	}
	in := (*calls)[1].input
	if ops(*calls) != "GetCategoryDetail,Web_UpdateCategory,GetCategoryDetail" || in["name"] != "Books & Toys" || in["icon"] != "📚" || in["group"] != "g1" || in["rolloverStartMonth"] != "2026-08-01" {
		t.Fatalf("requests %v, input %v", ops(*calls), in)
	}

	cat["isSystemCategory"] = true
	calls = fakeMonarchData(t, map[string]map[string]any{"GetCategoryDetail": {"category": cat}})
	if err := runCmd(t, newCategoryRolloverCmd(), "c1", "--start", "2026-08", "--yes"); err == nil || ops(*calls) != "GetCategoryDetail" {
		t.Fatalf("system category: err %v, requests %v", err, ops(*calls))
	}
}

func TestCategoryRename(t *testing.T) {
	cats := map[string]any{"categories": []any{
		map[string]any{"id": "c1", "name": "Riley's Allowance"},
		map[string]any{"id": "c2", "name": "Riley's Activities"},
	}}
	calls := fakeMonarchData(t, map[string]map[string]any{"GetCategories": cats})
	if err := runCmd(t, newCategoryRenameCmd(), "c1", "--name", "riley's activities", "--yes"); err == nil || ops(*calls) != "GetCategories" {
		t.Fatalf("duplicate: err %v, requests %v", err, ops(*calls))
	}

	cat := map[string]any{"id": "c1", "name": "Riley General Expenses", "icon": "💰", "group": map[string]any{"id": "g1"}}
	calls = fakeMonarchData(t, map[string]map[string]any{"GetCategories": cats, "GetCategoryDetail": {"category": cat}})
	if err := runCmd(t, newCategoryRenameCmd(), "c1", "--name", "Riley General Expenses", "--yes"); err != nil {
		t.Fatal(err)
	}
	in := (*calls)[2].input
	if ops(*calls) != "GetCategories,GetCategoryDetail,Web_UpdateCategory,GetCategoryDetail" || in["name"] != "Riley General Expenses" || in["icon"] != "💰" || in["group"] != "g1" {
		t.Fatalf("requests %v, input %v", ops(*calls), in)
	}
}
