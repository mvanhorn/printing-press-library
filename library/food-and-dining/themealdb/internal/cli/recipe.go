// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

type recipeLinks struct {
	Page        string `json:"page"`
	Image       string `json:"image,omitempty"`
	ImageSmall  string `json:"image_small,omitempty"`
	ImageMedium string `json:"image_medium,omitempty"`
	ImageLarge  string `json:"image_large,omitempty"`
	Youtube     string `json:"youtube,omitempty"`
	Source      string `json:"source,omitempty"`
}

type recipeCard struct {
	mealRecord
	Steps      []string    `json:"steps"`
	Links      recipeLinks `json:"links"`
	DataSource string      `json:"data_source"`
}

func buildRecipeCard(m mealRecord, source string) recipeCard {
	links := recipeLinks{Page: mealPageURL(m.ID), Youtube: m.Youtube, Source: m.Source}
	if m.Thumb != "" {
		links.Image = m.Thumb
		links.ImageSmall = m.Thumb + "/small"
		links.ImageMedium = m.Thumb + "/medium"
		links.ImageLarge = m.Thumb + "/large"
	}
	return recipeCard{mealRecord: m, Steps: mealSteps(m.Instructions), Links: links, DataSource: source}
}

// findLocalMeal looks a meal up in the local mirror by ID or exact name.
func findLocalMeal(cmd *cobra.Command, flags *rootFlags, dbPath, query string) (mealRecord, bool) {
	if _, err := os.Stat(dbPath); err != nil {
		return mealRecord{}, false
	}
	meals, err := loadLocalMeals(cmd, flags, dbPath)
	if err != nil {
		return mealRecord{}, false
	}
	for _, m := range meals {
		if m.ID == query || strings.EqualFold(m.Name, query) {
			return m, true
		}
	}
	lower := strings.ToLower(query)
	for _, m := range meals {
		if strings.Contains(strings.ToLower(m.Name), lower) {
			return m, true
		}
	}
	return mealRecord{}, false
}

func newNovelRecipeCmd(flags *rootFlags) *cobra.Command {
	var dbPath string
	cmd := &cobra.Command{
		Use:   "recipe [meal-id-or-name]",
		Short: "One recipe with ingredients paired to their measures, numbered steps, and source, video and page links.",
		Long: strings.Trim(`
Use this command to read one full recipe with paired ingredients and steps.
Do NOT use this command to combine ingredients across several meals; use 'shopping-list' instead.

Pass a numeric meal ID (fastest) or a meal name. Names resolve to an exact
case-insensitive match when one exists, otherwise the first partial match.
Blank measures stay blank; nothing is invented. Falls back to the local mirror
when the API is unreachable.`, "\n"),
		Example: strings.Trim(`
  themealdb-pp-cli recipe 52772
  themealdb-pp-cli recipe "Spicy Arrabiata Penne" --agent
  themealdb-pp-cli recipe 52772 --agent --select name,ingredients`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "meal-id-or-name=52772"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "recipe")
			}
			if len(args) == 0 || strings.TrimSpace(strings.Join(args, " ")) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a meal ID or name is required, e.g. recipe 52772"))
			}
			query := strings.TrimSpace(strings.Join(args, " "))
			dbPath = resolveMealDBPath(dbPath)
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			var (
				meal   mealRecord
				found  bool
				err    error
				source = "live"
			)
			if flags.dataSource != "local" {
				if isNumericID(query) {
					meal, found, err = fetchMealLive(ctx, flags, query)
				} else {
					meal, found, err = searchMealLive(ctx, flags, query)
				}
			}
			if flags.dataSource == "local" || (err != nil && flags.dataSource != "live") {
				if local, ok := findLocalMeal(cmd, flags, dbPath, query); ok {
					meal, found, err, source = local, true, nil, "local"
				}
			}
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			if !found {
				return notFoundErr(fmt.Errorf("no meal matches %q; try 'meals search --name <partial>'", query))
			}
			card := buildRecipeCard(meal, source)
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), card, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "%s (#%s)\n", card.Name, card.ID)
			meta := []string{}
			for _, part := range []string{card.Category, card.Area, card.Country} {
				if part != "" {
					meta = append(meta, part)
				}
			}
			if len(meta) > 0 {
				fmt.Fprintln(w, strings.Join(meta, " · "))
			}
			fmt.Fprintln(w, "\nIngredients:")
			for _, line := range card.Ingredients {
				if line.Measure != "" {
					fmt.Fprintf(w, "  - %s: %s\n", line.Ingredient, line.Measure)
				} else {
					fmt.Fprintf(w, "  - %s\n", line.Ingredient)
				}
			}
			fmt.Fprintln(w, "\nSteps:")
			for i, step := range card.Steps {
				fmt.Fprintf(w, "  %d. %s\n", i+1, step)
			}
			fmt.Fprintln(w, "\nLinks:")
			writeLines(w, "  page: "+card.Links.Page)
			if card.Links.Youtube != "" {
				writeLines(w, "  video: "+card.Links.Youtube)
			}
			if card.Links.Source != "" {
				writeLines(w, "  source: "+card.Links.Source)
			}
			fmt.Fprintln(w, "\nData: TheMealDB (www.themealdb.com)")
			return nil
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path used for the offline fallback (default: resolved data directory data.db)")
	return cmd
}
