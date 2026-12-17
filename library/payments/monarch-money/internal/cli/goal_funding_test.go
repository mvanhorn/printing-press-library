package cli

import (
	"reflect"
	"strings"
	"testing"
)

func TestGoalCents(t *testing.T) {
	if got, err := goalCents("-5.01"); err != nil || got != -501 {
		t.Fatalf("negative balance: got %d, %v", got, err)
	}
	for _, value := range []string{"1e3", "1.000000001", "0x1p4", "1_000", "NaN", ""} {
		if _, err := goalCents(value); err == nil {
			t.Errorf("accepted %q", value)
		}
	}
}

func TestGoalCreate(t *testing.T) {
	const list = "GetSavingsGoals"
	const write = list + ",Common_CreateSavingsGoals,Common_SavingsGoal"
	for name, tc := range map[string]struct {
		preview          bool
		existing         []any
		changed          map[string]any
		wantOps, wantErr string
	}{
		"preview":         {preview: true, wantOps: list},
		"duplicate":       {existing: []any{map[string]any{"name": " trip ", "isArchived": true}}, wantOps: list, wantErr: "already exists"},
		"unreadable goal": {existing: []any{nil}, wantOps: list, wantErr: "cannot verify"},
		"confirmed":       {wantOps: write},
		"wrong target":    {changed: map[string]any{"targetAmount": 100.24}, wantOps: write, wantErr: "details differ"},
		"archived":        {changed: map[string]any{"isArchived": true}, wantOps: write, wantErr: "details differ"},
		"missing plan":    {changed: map[string]any{"plannedMonthlyContribution": nil}, wantOps: write, wantErr: "expected zero"},
		"nonzero balance": {changed: map[string]any{"currentBalance": 0.01}, wantOps: write, wantErr: "expected zero"},
	} {
		t.Run(name, func(t *testing.T) {
			if tc.existing == nil {
				tc.existing = []any{map[string]any{"name": "Home"}}
			}
			saved := map[string]any{"id": "goal", "name": "Trip", "type": "vacation", "targetAmount": 100.25, "isArchived": false, "currentBalance": 0, "plannedMonthlyContribution": 0}
			for k, v := range tc.changed {
				saved[k] = v
			}
			calls := fakeMonarchData(t, map[string]map[string]any{
				"GetSavingsGoals":           {"savingsGoals": tc.existing},
				"Common_CreateSavingsGoals": {"createSavingsGoals": map[string]any{"savingsGoals": []any{map[string]any{"id": "goal"}}}},
				"Common_SavingsGoal":        {"savingsGoal": saved},
			})
			args := []string{"create", "--name", "Trip", "--type", "vacation", "--target", "100.25"}
			if !tc.preview {
				args = append(args, "--yes")
			}
			err := runCmd(t, newGoalsCmd(), args...)
			checkGoalCalls(t, *calls, err, tc.wantOps, tc.wantErr)
			if tc.wantOps == write {
				want := map[string]any{"goals": []any{map[string]any{"name": "Trip", "type": "vacation", "targetAmount": 100.25, "plannedMonthlyContribution": 0.0}}}
				if got := (*calls)[1].input; !reflect.DeepEqual(got, want) {
					t.Errorf("creation input %v, want %v", got, want)
				}
			}
		})
	}
}

func TestGoalContribute(t *testing.T) {
	const read = "Common_SavingsGoal"
	const preview = read + ",GetAccounts"
	const write = preview + ",Common_ContributeToSavingsGoal," + read
	for name, tc := range map[string]struct {
		preview          bool
		cash             float64
		expected         string
		eventAccount     string
		balance          float64
		wantOps, wantErr string
	}{
		"preview":            {preview: true, cash: 2.71, expected: "-2.71", wantOps: preview},
		"missing balance":    {cash: 2.71, wantErr: "provide --expect-balance"},
		"stale balance":      {cash: 2.71, expected: "-2.70", wantOps: read, wantErr: "goal balance is"},
		"insufficient funds": {cash: 2.70, expected: "-2.71", wantOps: preview, wantErr: "sufficient balance"},
		"confirmed":          {cash: 2.71, expected: "-2.71", eventAccount: "savings", wantOps: write},
		"wrong source":       {cash: 2.71, expected: "-2.71", eventAccount: "other", wantOps: write, wantErr: "contribution missing"},
		"wrong balance":      {cash: 2.71, expected: "-2.71", eventAccount: "savings", balance: 0.01, wantOps: write, wantErr: "expected balance"},
	} {
		t.Run(name, func(t *testing.T) {
			account := map[string]any{"id": "savings", "displayName": "Savings", "isAsset": true, "isHidden": false, "currentBalance": tc.cash}
			event := map[string]any{"id": "event", "type": "contribution", "amount": 2.71, "account": map[string]any{"id": tc.eventAccount}}
			calls := fakeMonarchSeq(t, map[string][]map[string]any{
				"Common_SavingsGoal": {
					{"savingsGoal": map[string]any{"id": "goal", "name": "Trip", "isArchived": true, "currentBalance": -2.71}},
					{"savingsGoal": map[string]any{"id": "goal", "isArchived": true, "currentBalance": tc.balance, "goalEvents": []any{event}}},
				},
				"GetAccounts":                    {{"accounts": []any{account}}},
				"Common_ContributeToSavingsGoal": {{"createSavingsGoalContribution": map[string]any{"goalEvent": map[string]any{"id": "event"}}}},
			})
			args := []string{"contribute", "goal", "--account-id", "savings", "--amount", "2.71"}
			if tc.expected != "" {
				args = append(args, "--expect-balance="+tc.expected)
			}
			if !tc.preview {
				args = append(args, "--yes")
			}
			err := runCmd(t, newGoalsCmd(), args...)
			checkGoalCalls(t, *calls, err, tc.wantOps, tc.wantErr)
			if tc.wantOps == write {
				want := map[string]any{"id": "goal", "accountId": "savings", "amount": 2.71}
				if got := (*calls)[2].input; !reflect.DeepEqual(got, want) {
					t.Errorf("contribution input %v, want %v", got, want)
				}
			}
		})
	}
}

func checkGoalCalls(t *testing.T, calls []fakeCall, err error, wantOps, wantErr string) {
	t.Helper()
	if got := ops(calls); got != wantOps {
		t.Fatalf("operations %q, want %q", got, wantOps)
	}
	if wantErr == "" && err != nil || wantErr != "" && (err == nil || !strings.Contains(err.Error(), wantErr)) {
		t.Fatalf("got %v, want error %q", err, wantErr)
	}
}
