// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type similarMeal struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Area     string   `json:"area,omitempty"`
	Category string   `json:"category,omitempty"`
	Score    float64  `json:"score"`
	Shared   []string `json:"shared"`
	Page     string   `json:"page"`
}

type similarResult struct {
	Meal    *pickedMeal   `json:"meal"`
	Similar []similarMeal `json:"similar"`
	Note    string        `json:"note,omitempty"`
}

// similarityStaples are near-universal ingredients that would make unrelated
// meals look alike; they are left out of the overlap score.
var similarityStaples = []string{"salt", "pepper", "black pepper", "water", "oil", "olive oil", "vegetable oil"}

func ingredientSet(m mealRecord) (map[string]string, []string) {
	set := map[string]string{}
	keys := []string{}
	staples := map[string]bool{}
	for _, s := range similarityStaples {
		staples[strings.Join(ingredientWords(s), " ")] = true
	}
	for _, line := range m.Ingredients {
		k := strings.Join(ingredientWords(line.Ingredient), " ")
		if staples[k] {
			continue
		}
		if _, ok := set[k]; !ok {
			set[k] = line.Ingredient
			keys = append(keys, k)
		}
	}
	return set, keys
}

// rankSimilar scores meals by Jaccard overlap of normalized ingredient sets.
func rankSimilar(meals []mealRecord, target mealRecord, limit int) []similarMeal {
	targetSet, targetKeys := ingredientSet(target)
	out := []similarMeal{}
	for _, m := range meals {
		if m.ID == target.ID {
			continue
		}
		set, _ := ingredientSet(m)
		shared := []string{}
		for _, k := range targetKeys {
			if _, ok := set[k]; ok {
				shared = append(shared, targetSet[k])
			}
		}
		if len(shared) == 0 {
			continue
		}
		union := len(targetSet) + len(set) - len(shared)
		score := float64(len(shared)) / float64(union)
		out = append(out, similarMeal{ID: m.ID, Name: m.Name, Area: firstNonEmpty(m.Area, m.Country), Category: m.Category,
			Score: float64(int(score*1000+0.5)) / 1000, Shared: shared, Page: mealPageURL(m.ID)})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Name < out[j].Name
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func newNovelSimilarCmd(flags *rootFlags) *cobra.Command {
	var limit int
	var dbPath string
	cmd := &cobra.Command{
		Use:   "similar [meal-id]",
		Short: "Find meals that share the most ingredients with one you liked.",
		Long: strings.Trim(`
Use this command when you start from a meal you like.
Do NOT use this command when you start from ingredients; use 'pantry' instead.

Reads the local mirror (run 'themealdb-pp-cli sync' first) and ranks every
other meal by ingredient overlap (Jaccard score, 0-1). Common staples (salt,
pepper, water, oil) are ignored. A target meal missing from the mirror is
looked up live.`, "\n"),
		Example: strings.Trim(`
  themealdb-pp-cli similar 52772
  themealdb-pp-cli similar 52772 --limit 5 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "meal-id=52772"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "similar")
			}
			if len(args) == 0 || !isNumericID(args[0]) {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a numeric meal ID is required, e.g. similar 52772"))
			}
			id := args[0]
			dbPath = resolveMealDBPath(dbPath)
			result := similarResult{Similar: []similarMeal{}}
			if stop, err := missingMirror(cmd, flags, dbPath, result); stop {
				return err
			}
			meals, err := loadLocalMeals(cmd, flags, dbPath)
			if err != nil {
				return err
			}
			var target *mealRecord
			for i := range meals {
				if meals[i].ID == id {
					target = &meals[i]
					break
				}
			}
			if target == nil && flags.dataSource != "local" {
				// The target may be newer than the last sync: look it up live,
				// then compare it against the local mirror.
				ctx, cancel := boundCtx(cmd.Context(), flags)
				m, found, lookupErr := fetchMealLive(ctx, flags, id)
				cancel()
				if lookupErr != nil {
					return classifyAPIError(cmd.OutOrStdout(), lookupErr, flags)
				}
				if found {
					target = &m
				}
			}
			if target == nil {
				return notFoundErr(fmt.Errorf("no meal with ID %s; find IDs with 'meals search --name <dish>'", id))
			}
			result.Meal = &pickedMeal{ID: target.ID, Name: target.Name, Category: target.Category, Area: firstNonEmpty(target.Area, target.Country), Page: mealPageURL(target.ID)}
			result.Similar = rankSimilar(meals, *target, limit)
			if len(result.Similar) == 0 {
				result.Note = "no other synced meal shares an ingredient with this one; if the mirror is empty, run themealdb-pp-cli sync"
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), result, flags)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "Meals like %s (#%s):\n", target.Name, target.ID)
			for _, s := range result.Similar {
				fmt.Fprintf(w, "  %.2f  %s (#%s)  shares: %s\n", s.Score, s.Name, s.ID, strings.Join(s.Shared, ", "))
			}
			if result.Note != "" {
				fmt.Fprintln(w, result.Note)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum similar meals to return")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}
