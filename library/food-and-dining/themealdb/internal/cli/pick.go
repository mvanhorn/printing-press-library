// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type pickedMeal struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category,omitempty"`
	Area     string `json:"area,omitempty"`
	Page     string `json:"page"`
}

type pickResult struct {
	Candidates int          `json:"candidates"`
	Picks      []pickedMeal `json:"picks"`
	Note       string       `json:"note,omitempty"`
}

func filterMeals(meals []mealRecord, category string, area map[string]bool, ingredient string) []mealRecord {
	out := []mealRecord{}
	for _, m := range meals {
		if category != "" && !mealMatchesCategory(m, category) {
			continue
		}
		if len(area) > 0 && !mealMatchesArea(m, area) {
			continue
		}
		if ingredient != "" && !mealHasIngredient(m, ingredient) {
			continue
		}
		out = append(out, m)
	}
	return out
}

func newNovelPickCmd(flags *rootFlags) *cobra.Command {
	var flagCategory, flagArea, flagIngredient, dbPath string
	var count int
	var seed int64
	cmd := &cobra.Command{
		Use:   "pick",
		Short: "Random meal ideas filtered by category, cuisine and ingredient, several at a time.",
		Long: strings.Trim(`
Use this command for random suggestions with filters.
Do NOT use this command to rank meals by ingredients you have; use 'pantry' instead.

Samples the local mirror (run 'themealdb-pp-cli sync' first). --area matches
either the cuisine name or the country, so Belgian and Belgium both work.
Pass --seed for a repeatable pick.`, "\n"),
		Example: strings.Trim(`
  themealdb-pp-cli pick --area Thai --count 3
  themealdb-pp-cli pick --category Seafood --ingredient garlic --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "pick")
			}
			if count < 1 {
				return usageErr(fmt.Errorf("--count must be at least 1"))
			}
			dbPath = resolveMealDBPath(dbPath)
			result := pickResult{Picks: []pickedMeal{}}
			if stop, err := missingMirror(cmd, flags, dbPath, result); stop {
				return err
			}
			meals, err := loadLocalMeals(cmd, flags, dbPath)
			if err != nil {
				return err
			}
			candidates := filterMeals(meals, flagCategory, areaTerms(flagArea, loadAreaPairs(cmd, dbPath)), flagIngredient)
			result.Candidates = len(candidates)
			if seed == 0 {
				seed = time.Now().UnixNano()
			}
			rng := rand.New(rand.NewSource(seed)) // #nosec G404 -- meal suggestions, not security.
			rng.Shuffle(len(candidates), func(i, j int) { candidates[i], candidates[j] = candidates[j], candidates[i] })
			if len(candidates) > count {
				candidates = candidates[:count]
			}
			for _, m := range candidates {
				result.Picks = append(result.Picks, pickedMeal{ID: m.ID, Name: m.Name, Category: m.Category, Area: firstNonEmpty(m.Area, m.Country), Page: mealPageURL(m.ID)})
			}
			if len(result.Picks) == 0 {
				result.Note = fmt.Sprintf("no synced meal matches these filters (local mirror has %d meals); check spelling with 'areas' or 'categories', or run 'themealdb-pp-cli sync' to mirror the full catalog", len(meals))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), result, flags)
			}
			w := cmd.OutOrStdout()
			if len(result.Picks) == 0 {
				fmt.Fprintln(w, result.Note)
				return nil
			}
			for _, p := range result.Picks {
				fmt.Fprintf(w, "%s (#%s) %s / %s\n", p.Name, p.ID, p.Category, p.Area)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagCategory, "category", "", "Only meals in this category (e.g. Seafood)")
	cmd.Flags().StringVar(&flagArea, "area", "", "Only meals from this area or country (e.g. Thai or Thailand)")
	cmd.Flags().StringVar(&flagIngredient, "ingredient", "", "Only meals that use this ingredient (e.g. garlic)")
	cmd.Flags().IntVar(&count, "count", 3, "How many meals to pick")
	cmd.Flags().Int64Var(&seed, "seed", 0, "Random seed for a repeatable pick (0 = random)")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}
