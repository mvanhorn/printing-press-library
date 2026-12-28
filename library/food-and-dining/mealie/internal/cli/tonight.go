// Copyright 2026 Aaron Ky-Riesenbach and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.

// pp:data-source live
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/internal/kitchen"

	"github.com/spf13/cobra"
)

type tonightMeal struct {
	EntryType   string               `json:"type"`
	Name        string               `json:"name"`
	Slug        string               `json:"slug,omitempty"`
	Note        string               `json:"note,omitempty"`
	Servings    float64              `json:"servings,omitempty"`
	TotalTime   string               `json:"total_time,omitempty"`
	Ingredients []kitchen.ScaledLine `json:"ingredients"`
	Steps       []string             `json:"steps"`
}

func recipeFactor(recipe kitchen.RecipeSummary, servings, planned float64) float64 {
	if base := kitchen.ServingsOf(recipe); servings > 0 && base > 0 {
		return servings / base
	}
	if planned > 0 {
		return planned
	}
	return 1
}

func stepTexts(steps []kitchen.Step) []string {
	texts := make([]string, 0, len(steps))
	for _, step := range steps {
		texts = append(texts, strings.TrimSpace(step.Text))
	}
	return texts
}

func mealText(meal tonightMeal) []string {
	heading := strings.ToUpper(meal.EntryType) + ": " + meal.Name
	if meal.Servings > 0 {
		heading += " (serves " + kitchen.FormatQuantity(meal.Servings) + ")"
	}
	lines := []string{heading}
	if meal.Note != "" {
		lines = append(lines, meal.Note)
	}
	for _, ingredient := range meal.Ingredients {
		if ingredient.Section != "" {
			lines = append(lines, ingredient.Section)
		}
		if ingredient.Display != "" {
			lines = append(lines, "  - "+ingredient.Display)
		}
	}
	for index, step := range meal.Steps {
		lines = append(lines, fmt.Sprintf("%d. %s", index+1, step))
	}
	return append(lines, "")
}

func newNovelTonightCmd(flags *rootFlags) *cobra.Command {
	var servings float64
	var entryType string
	cmd := &cobra.Command{
		Use:         "tonight",
		Short:       "See what is planned today with ingredients and steps in one view.",
		Example:     "  mealie-pp-cli tonight --agent\n  mealie-pp-cli tonight --type dinner --servings 6",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "tonight")
			}
			if entryType != "" && !slices.Contains(planEntryTypes, entryType) {
				return usageErr(fmt.Errorf("--type must be one of: %s", strings.Join(planEntryTypes, ", ")))
			}
			today, err := parseDay("today")
			if err != nil {
				return err
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			entries, err := m.planBetween(today, 1)
			if err != nil {
				return err
			}
			meals := make([]tonightMeal, 0, len(entries))
			for _, entry := range entries {
				if entryType != "" && entry.EntryType != entryType {
					continue
				}
				meal := tonightMeal{EntryType: entry.EntryType, Name: kitchen.EntryName(entry), Note: entry.Text, Ingredients: []kitchen.ScaledLine{}, Steps: []string{}}
				if entry.Recipe != nil {
					recipe, err := m.recipeDetail(entry.Recipe.Slug)
					if err != nil {
						return err
					}
					factor := recipeFactor(recipe.RecipeSummary, servings, entry.RecipeScale)
					if servings > 0 && kitchen.ServingsOf(recipe.RecipeSummary) == 0 {
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s records no servings, so it is not scaled to --servings\n", recipe.Name)
					}
					meal.Slug, meal.TotalTime = recipe.Slug, recipe.TotalTime
					meal.Servings = kitchen.ServingsOf(recipe.RecipeSummary) * factor
					meal.Ingredients = kitchen.ScaleIngredients(recipe.Ingredients, factor)
					meal.Steps = stepTexts(recipe.Steps)
				}
				meals = append(meals, meal)
			}
			return emit(cmd, flags, meals, func() []string {
				if len(meals) == 0 {
					return []string{"Nothing is planned for today."}
				}
				lines := []string{}
				for _, meal := range meals {
					lines = append(lines, mealText(meal)...)
				}
				return lines
			})
		},
	}
	cmd.Flags().Float64Var(&servings, "servings", 0, "Scale every recipe to this many servings")
	cmd.Flags().StringVar(&entryType, "type", "", "Only this meal: breakfast, lunch, dinner, side, snack, drink or dessert")
	return cmd
}
