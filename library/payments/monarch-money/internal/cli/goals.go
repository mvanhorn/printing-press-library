package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

const savingsGoalsQuery = `query GetSavingsGoals {
  savingsGoals { id name currentBalance targetAmount isArchived }
}`

const linkTransactionToGoalMutation = `mutation Common_LinkTransactionToGoal($input: LinkTransactionToGoalInput!) {
  linkTransactionToGoal(input: $input) {
    errors {
      ...PayloadErrorFields
    }
    goalEvent {
      id
      amount
      type
      goal { id name }
    }
  }
}

fragment PayloadErrorFields on PayloadError {
  fieldErrors {
    field
    messages
  }
  message
  code
}`

func newGoalsCmd() *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "goals",
		Short: "List savings goals, create a goal or record a contribution.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			data, err := graphql("GetSavingsGoals", savingsGoalsQuery, nil)
			if err != nil {
				return err
			}
			if jsonOut {
				return printJSON(data)
			}
			goals, _ := data["savingsGoals"].([]any)
			for _, g := range goals {
				m := asMap(g)
				fmt.Printf("%s\t%s\t%v / %v\n", str(m["id"]), str(m["name"]), m["currentBalance"], m["targetAmount"])
			}
			return nil
		},
	}
	cmd.AddCommand(newGoalCreateCmd(), newGoalContributeCmd())
	cmd.Flags().BoolVar(&jsonOut, "json", false, "Output raw JSON")
	return cmd
}

func newTransactionLinkGoalCmd() *cobra.Command {
	var goalID, accountID string
	var unlink, yes, jsonOut bool
	cmd := &cobra.Command{
		Use:   "link-goal <transaction-id>",
		Short: "Link a transaction to a savings goal, or unlink it with --unlink.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if unlink == (goalID != "") {
				return fmt.Errorf("provide exactly one of --goal-id or --unlink")
			}
			input := map[string]any{"transactionId": args[0], "goalId": nil}
			if !unlink {
				input["goalId"] = goalID
			}
			if accountID != "" {
				input["accountId"] = accountID
			}
			vars := map[string]any{"input": input}
			if !yes {
				return printDryRun("Common_LinkTransactionToGoal", vars)
			}
			data, err := graphql("Common_LinkTransactionToGoal", linkTransactionToGoalMutation, vars)
			if err != nil {
				return err
			}
			root := asMap(data["linkTransactionToGoal"])
			if msg := payloadErrors(root["errors"]); msg != "" {
				return fmt.Errorf("link transaction to goal failed: %s", msg)
			}
			txn, err := fetchTransaction(args[0])
			if err != nil {
				return fmt.Errorf("goal link sent, but reading it back failed: %w", err)
			}
			event := asMap(txn["savingsGoalEvent"])
			if unlink && event != nil {
				return fmt.Errorf("unlink sent, but Monarch still shows goal %s", str(field(event, "goal", "name")))
			}
			if !unlink && str(field(event, "goal", "id")) != goalID {
				return fmt.Errorf("goal link sent, but Monarch shows savingsGoalEvent %v", txn["savingsGoalEvent"])
			}
			if jsonOut {
				return printJSON(txn)
			}
			if unlink {
				fmt.Printf("unlinked transaction %s from its goal\n", args[0])
				return nil
			}
			fmt.Printf("linked transaction %s to %s (%v)\n", args[0], str(field(event, "goal", "name")), event["amount"])
			return nil
		},
	}
	cmd.Flags().StringVar(&goalID, "goal-id", "", "Savings goal ID (see the goals command)")
	cmd.Flags().StringVar(&accountID, "account-id", "", "Account the goal money comes from; Monarch picks one when omitted")
	cmd.Flags().BoolVar(&unlink, "unlink", false, "Remove the transaction's goal link")
	cmd.Flags().BoolVar(&yes, "yes", false, "Apply the write; omitted means dry-run")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "Output the read-back transaction as JSON after applying")
	return cmd
}
