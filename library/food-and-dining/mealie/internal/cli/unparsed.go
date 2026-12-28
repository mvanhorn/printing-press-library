// Copyright 2026 Aaron Ky-Riesenbach and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.

// pp:data-source live
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"fmt"
	"sort"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/internal/kitchen"

	"github.com/spf13/cobra"
)

type unparsedRecipe struct {
	Name     string   `json:"name"`
	Slug     string   `json:"slug"`
	Unparsed int      `json:"unparsed_lines"`
	Total    int      `json:"total_lines"`
	Lines    []string `json:"lines"`
}

type unparsedReport struct {
	Recipes []unparsedRecipe `json:"recipes"`
	Scanned int              `json:"scanned_recipes"`
	Library int              `json:"library_recipes"`
	Note    string           `json:"note,omitempty"`
}

func newNovelUnparsedCmd(flags *rootFlags) *cobra.Command {
	var maxRecipes int
	cmd := &cobra.Command{
		Use:         "unparsed",
		Short:       "List recipes whose ingredients are not linked to foods yet.",
		Long:        "Use to find recipes needing ingredient parsing. Do NOT use it for duplicate records; use 'dupes'.",
		Example:     "  mealie-pp-cli unparsed --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "unparsed")
			}
			if maxRecipes < 1 {
				return usageErr(fmt.Errorf("--max-recipes must be at least 1"))
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			recipes, err := mealieList[kitchen.RecipeSummary](m, "/api/recipes", nil)
			if err != nil {
				return err
			}
			limit := maxRecipes
			if cliutil.IsDogfoodEnv() {
				limit = min(limit, 10)
			}
			report := unparsedReport{Recipes: []unparsedRecipe{}, Library: len(recipes), Scanned: min(limit, len(recipes))}
			for _, summary := range recipes[:report.Scanned] {
				recipe, err := m.recipeDetail(summary.Slug)
				if err != nil {
					return err
				}
				lines := kitchen.UnparsedLines(recipe.Ingredients)
				if len(lines) == 0 {
					continue
				}
				report.Recipes = append(report.Recipes, unparsedRecipe{Name: recipe.Name, Slug: recipe.Slug, Unparsed: len(lines), Total: len(recipe.Ingredients), Lines: lines})
			}
			sort.SliceStable(report.Recipes, func(i, j int) bool { return report.Recipes[i].Unparsed > report.Recipes[j].Unparsed })
			if report.Scanned < report.Library {
				report.Note = fmt.Sprintf("scanned %d of %d recipes; raise --max-recipes to check the rest", report.Scanned, report.Library)
			}
			return emit(cmd, flags, report, func() []string {
				lines := []string{}
				for _, recipe := range report.Recipes {
					lines = append(lines, fmt.Sprintf("%s  %d of %d lines unparsed", recipe.Slug, recipe.Unparsed, recipe.Total))
				}
				if len(lines) == 0 {
					lines = append(lines, "Every scanned ingredient is linked to a food.")
				}
				if report.Note != "" {
					lines = append(lines, report.Note)
				}
				return lines
			})
		},
	}
	cmd.Flags().IntVar(&maxRecipes, "max-recipes", 500, "Most recipes to inspect")
	return cmd
}
