// Copyright 2026 Aaron Ky-Riesenbach and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.

// pp:data-source live
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"fmt"
	"net/url"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/internal/kitchen"

	"github.com/spf13/cobra"
)

type rediscovered struct {
	Name   string  `json:"name"`
	Slug   string  `json:"slug"`
	Rating float64 `json:"rating,omitempty"`
	Added  string  `json:"added,omitempty"`
}

func newNovelRediscoverCmd(flags *rootFlags) *cobra.Command {
	var weeks, limit int
	var minRating float64
	cmd := &cobra.Command{
		Use:         "rediscover",
		Short:       "Surface good recipes you have not planned or cooked lately.",
		Example:     "  mealie-pp-cli rediscover --weeks 6 --agent",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "rediscover")
			}
			if weeks < 1 || weeks > 520 {
				return usageErr(fmt.Errorf("--weeks must be between 1 and 520"))
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			today, err := parseDay("today")
			if err != nil {
				return err
			}
			cutoff := today.AddDate(0, 0, -7*weeks)
			entries, err := mealieList[kitchen.PlanEntry](m, "/api/households/mealplans", url.Values{
				"start_date":           {cutoff.Format(kitchen.DateLayout)},
				"end_date":             {today.AddDate(1, 0, 0).Format(kitchen.DateLayout)},
				"include_week_entries": {"true"},
			})
			if err != nil {
				return err
			}
			cooked, err := mealieList[kitchen.RecipeSummary](m, "/api/recipes", url.Values{
				"queryFilter": {fmt.Sprintf("lastMade >= %q", cutoff.Format(kitchen.DateLayout))},
			})
			if err != nil {
				return err
			}
			recent := map[string]bool{}
			for _, entry := range entries {
				recent[entry.RecipeID] = true
			}
			for _, recipe := range cooked {
				recent[recipe.ID] = true
			}
			all, err := mealieList[kitchen.RecipeSummary](m, "/api/recipes", nil)
			if err != nil {
				return err
			}
			found := kitchen.Rediscover(all, recent, minRating, limit)
			results := make([]rediscovered, len(found))
			for index, recipe := range found {
				results[index] = rediscovered{Name: recipe.Name, Slug: recipe.Slug, Rating: recipe.Rating, Added: recipe.DateAdded}
			}
			return emit(cmd, flags, results, func() []string {
				if len(results) == 0 {
					return []string{"Every matching recipe was planned or cooked recently."}
				}
				lines := make([]string, len(results))
				for index, result := range results {
					lines[index] = result.Name
					if result.Rating > 0 {
						lines[index] += " (rated " + kitchen.FormatQuantity(result.Rating) + ")"
					}
				}
				return lines
			})
		},
	}
	cmd.Flags().IntVar(&weeks, "weeks", 6, "Skip recipes planned or cooked in the last N weeks")
	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum recipes to show")
	cmd.Flags().Float64Var(&minRating, "min-rating", 0, "Only recipes rated at least this high")
	return cmd
}
