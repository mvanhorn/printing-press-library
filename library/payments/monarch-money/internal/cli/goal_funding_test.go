package cli

import "testing"

func TestVerifyFunding(t *testing.T) {
	g := map[string]any{"currentBalance": 0.0, "goalEvents": []any{
		map[string]any{"id": "event", "type": "contribution", "amount": 2.71, "account": map[string]any{"id": "savings"}},
	}}
	if err := verifyFunding(g, "event", "savings", 271, 0); err != nil {
		t.Fatal(err)
	}
	if verifyFunding(g, "event", "other", 271, 0) == nil {
		t.Error("accepted the wrong source account")
	}
	if verifyFunding(g, "event", "savings", 271, 1) == nil {
		t.Error("accepted a one-cent discrepancy")
	}
}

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

func TestCheckGoalName(t *testing.T) {
	goals := []any{map[string]any{"name": " Trip ", "isArchived": true}}
	if err := checkGoalName(goals, "Home"); err != nil {
		t.Fatal(err)
	}
	if checkGoalName(goals, "trip") == nil {
		t.Error("accepted duplicate archived name")
	}
	if checkGoalName([]any{nil}, "Home") == nil {
		t.Error("ignored an unreadable goal")
	}
}

func TestVerifyCreatedGoal(t *testing.T) {
	g := map[string]any{"name": "Trip", "type": "vacation", "targetAmount": 100.25, "isArchived": false, "currentBalance": 0.0, "plannedMonthlyContribution": 0.0}
	if err := verifyCreatedGoal(g, "Trip", "vacation", 10025); err != nil {
		t.Fatal(err)
	}
	for field, value := range map[string]any{"targetAmount": 100.24, "plannedMonthlyContribution": nil, "currentBalance": 0.01, "isArchived": true} {
		original := g[field]
		g[field] = value
		if verifyCreatedGoal(g, "Trip", "vacation", 10025) == nil {
			t.Errorf("accepted %s=%v", field, value)
		}
		g[field] = original
	}
}
