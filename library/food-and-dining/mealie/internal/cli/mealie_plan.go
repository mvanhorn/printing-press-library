package cli

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/internal/kitchen"

	"github.com/spf13/cobra"
)

var planEntryTypes = []string{"breakfast", "lunch", "dinner", "side", "snack", "drink", "dessert"}

type planShoppingResult struct {
	Start   string               `json:"start"`
	Days    int                  `json:"days"`
	Recipes []string             `json:"recipes"`
	List    string               `json:"added_to_list,omitempty"`
	Items   []kitchen.MergedLine `json:"ingredients"`
}

type cookResult struct {
	Name         string   `json:"name"`
	Slug         string   `json:"slug"`
	MissingFoods []string `json:"missing_foods"`
	MissingTools []string `json:"missing_tools"`
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		group := &cobra.Command{
			Use:         "plan",
			Short:       "Plan meals by recipe name and turn the plan into a shopping list",
			Annotations: map[string]string{"pp:parent-group": "true"},
		}
		group.AddCommand(newPlanAddCmd(flags), newPlanWeekCmd(flags), newPlanShoppingListCmd(flags))
		addNovelCommandIfAbsent(root, group)
		addNovelCommandIfAbsent(root, newCookCmd(flags))
	})
}

func (m *mealie) planBetween(start time.Time, days int) ([]kitchen.PlanEntry, error) {
	return mealieList[kitchen.PlanEntry](m, "/api/households/mealplans", url.Values{
		"start_date":           {start.Format(kitchen.DateLayout)},
		"end_date":             {start.AddDate(0, 0, days-1).Format(kitchen.DateLayout)},
		"include_week_entries": {"true"},
		"orderBy":              {"date"},
	})
}

func checkDays(days int) error {
	if days < 1 || days > 366 {
		return usageErr(fmt.Errorf("--days must be between 1 and 366"))
	}
	return nil
}

func newPlanAddCmd(flags *rootFlags) *cobra.Command {
	var date, entryType, note string
	cmd := &cobra.Command{
		Use:         "add <recipe>",
		Short:       "Add a recipe to the meal plan by name",
		Example:     "  mealie-pp-cli plan add lasagne --date tomorrow --type dinner",
		Annotations: map[string]string{"pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "plan add")
			}
			if err := requireArg(cmd, args, "recipe"); err != nil {
				return err
			}
			if !slices.Contains(planEntryTypes, entryType) {
				return usageErr(fmt.Errorf("--type must be one of: %s", strings.Join(planEntryTypes, ", ")))
			}
			day, err := parseDay(date)
			if err != nil {
				return err
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			recipe, err := m.findRecipe(strings.Join(args, " "))
			if err != nil {
				return err
			}
			body := struct {
				Date      string `json:"date"`
				EntryType string `json:"entryType"`
				RecipeID  string `json:"recipeId"`
				Text      string `json:"text,omitempty"`
			}{day.Format(kitchen.DateLayout), entryType, recipe.ID, note}
			saved, err := mealiePost[kitchen.PlanEntry](m, "/api/households/mealplans", body)
			if err != nil {
				return err
			}
			return emit(cmd, flags, saved, func() []string {
				return []string{fmt.Sprintf("Planned %s for %s on %s (entry %d)", recipe.Name, entryType, body.Date, saved.ID)}
			})
		},
	}
	cmd.Flags().StringVar(&date, "date", "today", "Day to plan: YYYY-MM-DD, today or tomorrow")
	cmd.Flags().StringVar(&entryType, "type", "dinner", "Meal: "+strings.Join(planEntryTypes, ", "))
	cmd.Flags().StringVar(&note, "note", "", "Note shown with the plan entry")
	return cmd
}

func newPlanWeekCmd(flags *rootFlags) *cobra.Command {
	var start string
	var days int
	cmd := &cobra.Command{
		Use:         "week",
		Short:       "Show the meal plan day by day, including empty days",
		Example:     "  mealie-pp-cli plan week --start today --days 7",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "plan week")
			}
			if err := checkDays(days); err != nil {
				return err
			}
			first, err := parseDay(start)
			if err != nil {
				return err
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			entries, err := m.planBetween(first, days)
			if err != nil {
				return err
			}
			week := kitchen.Week(first, days, entries)
			return emit(cmd, flags, week, func() []string {
				lines := make([]string, 0, len(week))
				for _, day := range week {
					meals := make([]string, 0, len(day.Entries))
					for _, entry := range day.Entries {
						meals = append(meals, entry.EntryType+": "+entry.Name)
					}
					if len(meals) == 0 {
						meals = []string{"-"}
					}
					lines = append(lines, fmt.Sprintf("%s %-9s  %s", day.Date, day.Weekday, strings.Join(meals, "; ")))
				}
				return lines
			})
		},
	}
	cmd.Flags().StringVar(&start, "start", "today", "First day: YYYY-MM-DD, today or tomorrow")
	cmd.Flags().IntVar(&days, "days", 7, "Number of days to show")
	return cmd
}

func newPlanShoppingListCmd(flags *rootFlags) *cobra.Command {
	var start, list string
	var days int
	cmd := &cobra.Command{
		Use:         "shopping-list",
		Short:       "Combine the planned recipes' ingredients, optionally adding them to a list",
		Long:        "Without --list this previews the merged ingredients. With --list it asks Mealie to add every planned recipe to that shopping list, where Mealie merges the items itself.",
		Example:     "  mealie-pp-cli plan shopping-list --days 7",
		Annotations: map[string]string{"mcp:read-only-unless-flags": "list", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "plan shopping-list")
			}
			if err := checkDays(days); err != nil {
				return err
			}
			first, err := parseDay(start)
			if err != nil {
				return err
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			var target kitchen.ShoppingList
			if list != "" {
				if target, err = m.resolveList(list); err != nil {
					return err
				}
			}
			entries, err := m.planBetween(first, days)
			if err != nil {
				return err
			}
			type addition struct {
				RecipeID  string  `json:"recipeId"`
				Increment float64 `json:"recipeIncrementQuantity"`
			}
			additions := make([]addition, 0, len(entries))
			position := map[string]int{}
			slugs := make([]string, 0, len(entries))
			for _, entry := range entries {
				if entry.Recipe == nil {
					continue
				}
				scale := entry.RecipeScale
				if scale <= 0 {
					scale = 1
				}
				index, seen := position[entry.Recipe.ID]
				if !seen {
					position[entry.Recipe.ID] = len(additions)
					additions = append(additions, addition{RecipeID: entry.Recipe.ID, Increment: scale})
					slugs = append(slugs, entry.Recipe.Slug)
					continue
				}
				additions[index].Increment += scale
			}
			result := planShoppingResult{Start: first.Format(kitchen.DateLayout), Days: days, Recipes: []string{}, Items: []kitchen.MergedLine{}}
			portions := make([]kitchen.RecipePortion, 0, len(slugs))
			for index, slug := range slugs {
				recipe, err := m.recipeDetail(slug)
				if err != nil {
					return err
				}
				result.Recipes = append(result.Recipes, recipe.Name)
				portions = append(portions, kitchen.RecipePortion{Recipe: recipe.Name, Factor: additions[index].Increment, Items: recipe.Ingredients})
			}
			result.Items = kitchen.MergeIngredients(portions)
			if list != "" && len(additions) > 0 {
				if _, _, err := m.client.Post(m.ctx, "/api/households/shopping/lists/"+url.PathEscape(target.ID)+"/recipe", additions); err != nil {
					return m.fail(err)
				}
				result.List = target.Name
			}
			return emit(cmd, flags, result, func() []string {
				if len(result.Recipes) == 0 {
					return []string{"No recipes are planned in this period."}
				}
				lines := []string{"Recipes: " + strings.Join(result.Recipes, ", ")}
				for _, item := range result.Items {
					lines = append(lines, "  "+item.Display)
				}
				if result.List != "" {
					lines = append(lines, "Added to "+result.List)
				}
				return lines
			})
		},
	}
	cmd.Flags().StringVar(&start, "start", "today", "First day: YYYY-MM-DD, today or tomorrow")
	cmd.Flags().IntVar(&days, "days", 7, "Number of days to include")
	cmd.Flags().StringVar(&list, "list", "", "Add the ingredients to this shopping list")
	return cmd
}

func newCookCmd(flags *rootFlags) *cobra.Command {
	var have, tools []string
	var maxMissing, limit int
	cmd := &cobra.Command{
		Use:         "cook",
		Short:       "Suggest recipes from the foods and tools you name",
		Example:     "  mealie-pp-cli cook --have eggs --have flour --max-missing 3",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "cook")
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			params := url.Values{
				"limit":           {fmt.Sprint(limit)},
				"maxMissingFoods": {fmt.Sprint(maxMissing)},
			}
			if len(have) > 0 {
				foods, err := mealieList[kitchen.Food](m, "/api/foods", nil)
				if err != nil {
					return err
				}
				for _, name := range have {
					food, err := pickOne(name, "food", foods, kitchen.FoodCandidate)
					if err != nil {
						return err
					}
					params.Add("foods", food.ID)
				}
			}
			if len(tools) > 0 {
				known, err := mealieList[kitchen.Organizer](m, "/api/organizers/tools", nil)
				if err != nil {
					return err
				}
				for _, name := range tools {
					tool, err := pickOne(name, "tool", known, kitchen.OrganizerCandidate)
					if err != nil {
						return err
					}
					params.Add("tools", tool.ID)
				}
			}
			response, err := mealieGet[struct {
				Items []struct {
					Recipe       kitchen.RecipeSummary `json:"recipe"`
					MissingFoods []kitchen.Food        `json:"missingFoods"`
					MissingTools []kitchen.Organizer   `json:"missingTools"`
				} `json:"items"`
			}](m, "/api/recipes/suggestions", params)
			if err != nil {
				return err
			}
			results := make([]cookResult, 0, len(response.Items))
			for _, item := range response.Items {
				result := cookResult{Name: item.Recipe.Name, Slug: item.Recipe.Slug, MissingFoods: []string{}, MissingTools: []string{}}
				for _, food := range item.MissingFoods {
					result.MissingFoods = append(result.MissingFoods, food.Name)
				}
				for _, tool := range item.MissingTools {
					result.MissingTools = append(result.MissingTools, tool.Name)
				}
				results = append(results, result)
			}
			return emit(cmd, flags, results, func() []string {
				if len(results) == 0 {
					return []string{"No suggestions. Try a higher --max-missing."}
				}
				lines := make([]string, 0, len(results))
				for _, result := range results {
					line := result.Name
					if len(result.MissingFoods) > 0 {
						line += "  (missing: " + strings.Join(result.MissingFoods, ", ") + ")"
					}
					lines = append(lines, line)
				}
				return lines
			})
		},
	}
	cmd.Flags().StringSliceVar(&have, "have", nil, "Food you have, by name (repeatable)")
	cmd.Flags().StringSliceVar(&tools, "tool", nil, "Kitchen tool you have, by name (repeatable)")
	cmd.Flags().IntVar(&maxMissing, "max-missing", 5, "Most foods a suggestion may be missing")
	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum suggestions")
	return cmd
}
