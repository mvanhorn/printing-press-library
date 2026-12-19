package cli

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

const createGoalMutation = `mutation Common_CreateSavingsGoals($input: CreateSavingsGoalsInput!) {
  createSavingsGoals(input: $input) { savingsGoals { id } }
}`

const contributeMutation = `mutation Common_ContributeToSavingsGoal($input: CreateSavingsGoalContributionInput!) {
  createSavingsGoalContribution(input: $input) { goalEvent { id } }
}`

const goalFundingQuery = `query Common_SavingsGoal($id: ID!) {
  savingsGoal(id: $id) {
    id name currentBalance targetAmount type isArchived plannedMonthlyContribution
    goalEvents { id amount type account { id } }
  }
}`

var goalAmountPattern = regexp.MustCompile(`^-?[0-9]+(\.[0-9]{1,2})?$`)

func goalCents(value string) (int64, error) {
	value = strings.TrimSpace(value)
	if !goalAmountPattern.MatchString(value) {
		return 0, fmt.Errorf("use a decimal amount with at most two decimal places")
	}
	return toCents(value)
}

func checkGoalName(value any, name string) error {
	goals, ok := value.([]any)
	if !ok {
		return fmt.Errorf("cannot verify existing goals")
	}
	for _, v := range goals {
		existing, _ := asMap(v)["name"].(string)
		existing = strings.TrimSpace(existing)
		if existing == "" {
			return fmt.Errorf("cannot verify an existing goal name")
		}
		if strings.EqualFold(existing, name) {
			return fmt.Errorf("goal %q already exists", name)
		}
	}
	return nil
}

func verifyCreatedGoal(g map[string]any, name, kind string, cents int64) error {
	target, err := toCents(str(g["targetAmount"]))
	if err != nil || target != cents || g["name"] != name || g["type"] != kind || g["isArchived"] != false {
		return fmt.Errorf("goal details differ from request")
	}
	for _, field := range []string{"currentBalance", "plannedMonthlyContribution"} {
		value, err := toCents(str(g[field]))
		if err != nil || value != 0 {
			return fmt.Errorf("expected zero for %s, got %v", field, g[field])
		}
	}
	return nil
}

func readFunding(id string) (map[string]any, error) {
	data, err := graphql("Common_SavingsGoal", goalFundingQuery, map[string]any{"id": id})
	if err != nil {
		return nil, err
	}
	g := asMap(data["savingsGoal"])
	_, archivedKnown := g["isArchived"].(bool)
	if id == "" || g["id"] != id || g["currentBalance"] == nil || !archivedKnown {
		return nil, fmt.Errorf("missing goal, archive status or balance for %s", id)
	}
	return g, nil
}

func newGoalCreateCmd() *cobra.Command {
	var name, kind, target string
	var yes bool
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Preview a new savings goal with no monthly contribution.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			name = strings.TrimSpace(name)
			kind = strings.TrimSpace(kind)
			cents, err := goalCents(target)
			if name == "" || kind == "" || err != nil || cents <= 0 {
				return fmt.Errorf("provide a name, type and positive target in dollars and cents")
			}
			data, err := graphql("GetSavingsGoals", savingsGoalsQuery, nil)
			if err != nil {
				return err
			}
			if err := checkGoalName(data["savingsGoals"], name); err != nil {
				return err
			}
			goal := map[string]any{"name": name, "type": kind, "targetAmount": float64(cents) / 100, "plannedMonthlyContribution": 0}
			vars := map[string]any{"input": map[string]any{"goals": []any{goal}}}
			const op = "Common_CreateSavingsGoals"
			if !yes {
				return printDryRun(op, vars)
			}
			result, err := graphql(op, createGoalMutation, vars)
			if err != nil {
				return fmt.Errorf("check goals before retrying creation: %w", err)
			}
			created := asSlice(asMap(result["createSavingsGoals"])["savingsGoals"])
			var id string
			if len(created) == 1 {
				id, _ = asMap(created[0])["id"].(string)
			}
			if id == "" {
				return fmt.Errorf("creation unconfirmed, check goals before retrying")
			}

			g, err := readFunding(id)
			if err != nil {
				return fmt.Errorf("created goal %s, verification failed: %w", id, err)
			}
			if err := verifyCreatedGoal(g, name, kind, cents); err != nil {
				return fmt.Errorf("created goal %s, review before continuing: %w", id, err)
			}
			return printJSON(g)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Unique goal name")
	cmd.Flags().StringVar(&kind, "type", "other", "Monarch goal type")
	cmd.Flags().StringVar(&target, "target", "", "Target amount")
	cmd.Flags().BoolVar(&yes, "yes", false, "Create the goal after reviewing the preview")
	return cmd
}

func verifyFunding(g map[string]any, eventID, account string, amount, expected int64) error {
	balance, err := toCents(str(g["currentBalance"]))
	if err != nil || balance != expected {
		return fmt.Errorf("expected balance %s, got %v", centsString(expected), g["currentBalance"])
	}
	for _, v := range asSlice(g["goalEvents"]) {
		e := asMap(v)
		paid, err := toCents(str(e["amount"]))
		if eventID != "" && e["id"] == eventID && e["type"] == "contribution" && asMap(e["account"])["id"] == account && err == nil && paid == amount {
			return nil
		}
	}
	return fmt.Errorf("contribution missing or account or amount differs")
}

func newGoalContributeCmd() *cobra.Command {
	var account, amount, before string
	var yes bool
	cmd := &cobra.Command{
		Use:   "contribute GOAL_ID",
		Short: "Preview an allocation to an active or archived goal without moving bank funds.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := strings.TrimSpace(args[0])
			account = strings.TrimSpace(account)
			cents, err := goalCents(amount)
			if err != nil || cents <= 0 || account == "" || id == "" {
				return fmt.Errorf("provide goal ID, account ID and positive amount in dollars and cents")
			}
			expected, err := goalCents(before)
			if err != nil {
				return fmt.Errorf("provide --expect-balance with the current goal balance")
			}
			g, err := readFunding(id)
			if err != nil {
				return err
			}
			actual, err := toCents(str(g["currentBalance"]))
			if err != nil || actual != expected {
				return fmt.Errorf("goal balance is %v, expected %s", g["currentBalance"], before)
			}
			data, err := graphql("GetAccounts", accountsQuery, nil)
			if err != nil {
				return err
			}
			var source string
			for _, v := range asSlice(data["accounts"]) {
				a := asMap(v)
				cash, err := toCents(str(a["currentBalance"]))
				if a["id"] == account && a["isAsset"] == true && a["isHidden"] == false && err == nil && cash >= cents {
					source = str(a["displayName"])
				}
			}
			if source == "" {
				return fmt.Errorf("no visible asset account with that ID and sufficient balance")
			}
			vars := map[string]any{"input": map[string]any{"id": id, "accountId": account, "amount": float64(cents) / 100}}
			const op = "Common_ContributeToSavingsGoal"
			if !yes {
				fmt.Fprintf(cmd.ErrOrStderr(), "%s -> %s (archived %v), balance %s -> %s\n", source, g["name"], g["isArchived"], before, centsString(actual+cents))
				return printDryRun(op, vars)
			}
			result, err := graphql(op, contributeMutation, vars)
			if err != nil {
				return fmt.Errorf("check goal before retrying contribution: %w", err)
			}
			event, _ := asMap(asMap(result["createSavingsGoalContribution"])["goalEvent"])["id"].(string)
			updated, err := readFunding(id)
			if err != nil {
				return fmt.Errorf("contribution sent, verify before retrying: %w", err)
			}
			if err := verifyFunding(updated, event, account, cents, actual+cents); err != nil {
				return fmt.Errorf("contribution unconfirmed, check before retrying: %w", err)
			}
			return printJSON(map[string]any{"eventId": event, "goalId": id, "accountId": account, "currentBalance": updated["currentBalance"], "isArchived": updated["isArchived"]})
		},
	}
	cmd.Flags().StringVar(&account, "account-id", "", "Source account ID")
	cmd.Flags().StringVar(&amount, "amount", "", "Contribution amount")
	cmd.Flags().StringVar(&before, "expect-balance", "", "Required current goal balance, e.g. --expect-balance=-5")
	cmd.Flags().BoolVar(&yes, "yes", false, "Apply the contribution after reviewing the preview")
	return cmd
}
