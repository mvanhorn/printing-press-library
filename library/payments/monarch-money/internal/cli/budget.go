package cli

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

const categoryDetailQuery = `query GetCategoryDetail($id: UUID!) {
  category(id: $id) {
    id
    name
    icon
    isSystemCategory
    excludeFromBudget
    budgetVariability
    group { id name type }
    rolloverPeriod { id startMonth endMonth startingBalance type frequency }
  }
}`

const categoryBudgetQuery = `query GetCategoryBudget($startMonth: Date!, $endMonth: Date!) {
  budgetData(startMonth: $startMonth, endMonth: $endMonth) {
    monthlyAmountsByCategory {
      category { id name }
      monthlyAmounts { month plannedCashFlowAmount }
    }
  }
}`

const payloadErrorFragment = `
fragment PayloadErrorFields on PayloadError {
  fieldErrors {
    field
    messages
  }
  message
  code
}`

const createCategoryMutation = `mutation Web_CreateCategory($input: CreateCategoryInput!) {
  createCategory(input: $input) {
    errors {
      ...PayloadErrorFields
    }
    category { id name }
  }
}` + payloadErrorFragment

const updateCategoryMutation = `mutation Web_UpdateCategory($input: UpdateCategoryInput!) {
  updateCategory(input: $input) {
    errors {
      ...PayloadErrorFields
    }
    category { id name }
  }
}` + payloadErrorFragment

const updateBudgetItemMutation = `mutation Common_UpdateBudgetItem($input: UpdateOrCreateBudgetItemMutationInput!) {
  updateOrCreateBudgetItem(input: $input) {
    budgetItem { id budgetAmount }
  }
}`

// monthStart turns YYYY-MM or YYYY-MM-DD into the first day of that month.
func monthStart(s string) (string, error) {
	for _, layout := range []string{"2006-01", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01") + "-01", nil
		}
	}
	return "", fmt.Errorf("month must be YYYY-MM, got %q", s)
}

func fetchCategory(id string) (map[string]any, error) {
	data, err := graphql("GetCategoryDetail", categoryDetailQuery, map[string]any{"id": id})
	if err != nil {
		return nil, err
	}
	c := asMap(data["category"])
	if c == nil {
		return nil, fmt.Errorf("category %s not found", id)
	}
	return c, nil
}

// plannedAmount returns the category's planned amount for month and whether Monarch returned that month.
func plannedAmount(categoryID, month string) (float64, bool, error) {
	data, err := graphql("GetCategoryBudget", categoryBudgetQuery, map[string]any{"startMonth": month, "endMonth": month})
	if err != nil {
		return 0, false, err
	}
	for _, rv := range asSlice(field(asMap(data["budgetData"]), "monthlyAmountsByCategory")) {
		r := asMap(rv)
		if str(field(r, "category", "id")) != categoryID {
			continue
		}
		for _, mv := range asSlice(r["monthlyAmounts"]) {
			m := asMap(mv)
			if str(m["month"]) == month {
				return num(m["plannedCashFlowAmount"]), true, nil
			}
		}
	}
	return 0, false, nil
}

func rolloverInput(start string, balance float64) map[string]any {
	return map[string]any{
		"rolloverEnabled":         true,
		"rolloverStartMonth":      start,
		"rolloverStartingBalance": balance,
		"rolloverType":            "monthly",
		"rolloverFrequency":       "monthly",
	}
}

func newBudgetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "budget",
		Short: "Change planned budget amounts.",
	}
	cmd.AddCommand(newBudgetSetCmd())
	return cmd
}

func newBudgetSetCmd() *cobra.Command {
	var month string
	var amount float64
	var applyToFuture, yes bool
	cmd := &cobra.Command{
		Use:   "set <category-id>",
		Short: "Set one category's planned amount for a month. Dry-runs unless --yes is passed.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !cmd.Flags().Changed("month") || !cmd.Flags().Changed("amount") {
				return fmt.Errorf("--month and --amount are required")
			}
			start, err := monthStart(month)
			if err != nil {
				return err
			}
			if amount < 0 || math.IsNaN(amount) || math.IsInf(amount, 0) {
				return fmt.Errorf("--amount must be zero or positive")
			}
			vars := map[string]any{"input": map[string]any{
				"categoryId":    args[0],
				"startDate":     start,
				"timeframe":     "month",
				"amount":        amount,
				"applyToFuture": applyToFuture,
			}}
			if !yes {
				return printDryRun("Common_UpdateBudgetItem", vars)
			}
			before, found, err := plannedAmount(args[0], start)
			if err != nil {
				return err
			}
			if !found {
				return fmt.Errorf("category %s has no budget row for %s; check the ID with `categories`", args[0], start)
			}
			if _, err := graphql("Common_UpdateBudgetItem", updateBudgetItemMutation, vars); err != nil {
				return err
			}
			after, found, err := plannedAmount(args[0], start)
			if err != nil {
				return fmt.Errorf("budget write sent, but reading it back failed: %w", err)
			}
			if !found {
				return fmt.Errorf("budget write sent, but reading it back found no budget row for category %s in %s", args[0], start)
			}
			if math.Abs(after-amount) >= 0.005 {
				return fmt.Errorf("budget write sent, but Monarch now shows %s for %s instead of %s", money(after), start, money(amount))
			}
			return printJSON(map[string]any{"categoryId": args[0], "month": start, "before": before, "after": after, "appliedToFuture": applyToFuture})
		},
	}
	cmd.Flags().StringVar(&month, "month", "", "Month to change, YYYY-MM")
	cmd.Flags().Float64Var(&amount, "amount", 0, "Planned amount, as a positive number")
	cmd.Flags().BoolVar(&applyToFuture, "apply-to-future", false, "Also use this amount for later months")
	cmd.Flags().BoolVar(&yes, "yes", false, "Apply the write; omitted means dry-run")
	return cmd
}

func newCategoryCreateCmd() *cobra.Command {
	var groupID, name, icon, rolloverStart string
	var rolloverBalance float64
	var yes bool
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a category, optionally with rollover. Dry-runs unless --yes is passed.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			name = strings.TrimSpace(name)
			if name == "" || groupID == "" {
				return fmt.Errorf("--name and --group-id are required")
			}
			input := map[string]any{"group": groupID, "name": name, "icon": icon}
			if rolloverStart != "" {
				start, err := monthStart(rolloverStart)
				if err != nil {
					return err
				}
				for k, v := range rolloverInput(start, rolloverBalance) {
					input[k] = v
				}
			} else if cmd.Flags().Changed("rollover-balance") {
				return fmt.Errorf("--rollover-balance needs --rollover-start")
			}
			vars := map[string]any{"input": input}
			if !yes {
				return printDryRun("Web_CreateCategory", vars)
			}
			data, err := graphql("GetCategories", categoriesQuery, nil)
			if err != nil {
				return err
			}
			groupFound := false
			for _, v := range asSlice(data["categoryGroups"]) {
				if str(asMap(v)["id"]) == groupID {
					groupFound = true
				}
			}
			for _, v := range asSlice(data["categories"]) {
				c := asMap(v)
				if c["isDisabled"] != true && strings.EqualFold(str(c["name"]), name) {
					return fmt.Errorf("a category named %q already exists (%s)", str(c["name"]), str(c["id"]))
				}
			}
			if !groupFound {
				return fmt.Errorf("group %s not found; `categories --json` lists group IDs", groupID)
			}
			data, err = graphql("Web_CreateCategory", createCategoryMutation, vars)
			if err != nil {
				return err
			}
			root := asMap(data["createCategory"])
			if msg := payloadErrors(root["errors"]); msg != "" {
				return fmt.Errorf("create category failed: %s", msg)
			}
			id := str(field(root, "category", "id"))
			if id == "" {
				return fmt.Errorf("create category returned no ID")
			}
			after, err := fetchCategory(id)
			if err != nil {
				return fmt.Errorf("category %s created, but reading it back failed: %w", id, err)
			}
			return printJSON(after)
		},
	}
	cmd.Flags().StringVar(&groupID, "group-id", "", "Category group ID")
	cmd.Flags().StringVar(&name, "name", "", "Category name")
	cmd.Flags().StringVar(&icon, "icon", "🟧", "Category icon emoji")
	cmd.Flags().StringVar(&rolloverStart, "rollover-start", "", "Turn on monthly rollover starting this month, YYYY-MM")
	cmd.Flags().Float64Var(&rolloverBalance, "rollover-balance", 0, "Rollover starting balance")
	cmd.Flags().BoolVar(&yes, "yes", false, "Apply the write; omitted means dry-run")
	return cmd
}

func newCategoryRolloverCmd() *cobra.Command {
	var start string
	var balance float64
	var off, yes bool
	cmd := &cobra.Command{
		Use:   "rollover <category-id>",
		Short: "Turn monthly rollover on or off for a category. Dry-runs unless --yes is passed.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if off == (start != "") {
				return fmt.Errorf("pass either --start YYYY-MM or --off")
			}
			changes := map[string]any{"rolloverEnabled": false}
			if !off {
				s, err := monthStart(start)
				if err != nil {
					return err
				}
				changes = rolloverInput(s, balance)
			}
			if !yes {
				return printDryRun("Web_UpdateCategory", map[string]any{"id": args[0], "changes": changes})
			}
			before, err := fetchCategory(args[0])
			if err != nil {
				return err
			}
			if err := updateCategory(before, changes); err != nil {
				return err
			}
			after, err := fetchCategory(args[0])
			if err != nil {
				return fmt.Errorf("rollover write sent, but reading it back failed: %w", err)
			}
			period := asMap(after["rolloverPeriod"])
			if !off && (period == nil || str(period["startMonth"]) != str(changes["rolloverStartMonth"])) {
				return fmt.Errorf("rollover write sent, but Monarch shows rollover %v", after["rolloverPeriod"])
			}
			if off && period != nil && period["endMonth"] == nil {
				return fmt.Errorf("rollover write sent, but Monarch still shows rollover %v", period)
			}
			return printJSON(map[string]any{"before": before, "after": after})
		},
	}
	cmd.Flags().StringVar(&start, "start", "", "First rollover month, YYYY-MM")
	cmd.Flags().Float64Var(&balance, "starting-balance", 0, "Rollover starting balance")
	cmd.Flags().BoolVar(&off, "off", false, "Turn rollover off")
	cmd.Flags().BoolVar(&yes, "yes", false, "Apply the write; omitted means dry-run")
	return cmd
}

// updateCategory sends changes on top of the category's current fields.
func updateCategory(before map[string]any, changes map[string]any) error {
	if before["isSystemCategory"] == true {
		return fmt.Errorf("%s is a system category; change it in the Monarch app", str(before["name"]))
	}
	// ponytail: resend the current name, icon and group so the update can't blank them.
	input := map[string]any{
		"id":                before["id"],
		"name":              before["name"],
		"icon":              before["icon"],
		"group":             str(field(before, "group", "id")),
		"excludeFromBudget": before["excludeFromBudget"],
		"budgetVariability": before["budgetVariability"],
	}
	for k, v := range changes {
		input[k] = v
	}
	data, err := graphql("Web_UpdateCategory", updateCategoryMutation, map[string]any{"input": input})
	if err != nil {
		return err
	}
	if msg := payloadErrors(field(asMap(data["updateCategory"]), "errors")); msg != "" {
		return fmt.Errorf("update category failed: %s", msg)
	}
	return nil
}

func newCategoryRenameCmd() *cobra.Command {
	var name string
	var yes bool
	cmd := &cobra.Command{
		Use:   "rename <category-id>",
		Short: "Rename a category. Dry-runs unless --yes is passed.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name = strings.TrimSpace(name)
			if name == "" {
				return fmt.Errorf("--name is required")
			}
			if !yes {
				return printDryRun("Web_UpdateCategory", map[string]any{"id": args[0], "changes": map[string]any{"name": name}})
			}
			data, err := graphql("GetCategories", categoriesQuery, nil)
			if err != nil {
				return err
			}
			for _, v := range asSlice(data["categories"]) {
				c := asMap(v)
				if str(c["id"]) != args[0] && c["isDisabled"] != true && strings.EqualFold(str(c["name"]), name) {
					return fmt.Errorf("a category named %q already exists (%s)", str(c["name"]), str(c["id"]))
				}
			}
			before, err := fetchCategory(args[0])
			if err != nil {
				return err
			}
			if err := updateCategory(before, map[string]any{"name": name}); err != nil {
				return err
			}
			after, err := fetchCategory(args[0])
			if err != nil {
				return fmt.Errorf("rename sent, but reading it back failed: %w", err)
			}
			if str(after["name"]) != name {
				return fmt.Errorf("rename sent, but Monarch shows the name %q", str(after["name"]))
			}
			return printJSON(map[string]any{"id": args[0], "before": before["name"], "after": after["name"]})
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "New category name")
	cmd.Flags().BoolVar(&yes, "yes", false, "Apply the write; omitted means dry-run")
	return cmd
}
