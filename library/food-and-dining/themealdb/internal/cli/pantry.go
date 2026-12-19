// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type pantryMatch struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Category string   `json:"category,omitempty"`
	Area     string   `json:"area,omitempty"`
	Uses     []string `json:"uses"`
	Missing  []string `json:"missing"`
	Coverage float64  `json:"coverage"`
	Page     string   `json:"page"`
}

type pantryResult struct {
	Have         []string      `json:"have"`
	ScannedMeals int           `json:"scanned_meals"`
	Matches      []pantryMatch `json:"matches"`
	Note         string        `json:"note,omitempty"`
}

// rankPantry scores every meal by how many of the user's ingredients it uses
// and what it still needs. Meals that use none of them are excluded.
func rankPantry(meals []mealRecord, have, staples []string, maxMissing int, category string, area map[string]bool) []pantryMatch {
	matches := []pantryMatch{}
	for _, m := range meals {
		if category != "" && !mealMatchesCategory(m, category) {
			continue
		}
		if len(area) > 0 && !mealMatchesArea(m, area) {
			continue
		}
		usedTerms := map[string]bool{}
		missing := []string{}
		covered := 0
		for _, line := range m.Ingredients {
			lineCovered := false
			for _, h := range have {
				if ingredientMatches(h, line.Ingredient) {
					usedTerms[h] = true
					lineCovered = true
				}
			}
			if !lineCovered {
				for _, s := range staples {
					if ingredientExact(s, line.Ingredient) {
						lineCovered = true
						break
					}
				}
			}
			if lineCovered {
				covered++
			} else {
				missing = append(missing, line.Ingredient)
			}
		}
		if len(usedTerms) == 0 {
			continue
		}
		if maxMissing >= 0 && len(missing) > maxMissing {
			continue
		}
		uses := make([]string, 0, len(usedTerms))
		for _, h := range have {
			if usedTerms[h] {
				uses = append(uses, h)
			}
		}
		coverage := 0.0
		if len(m.Ingredients) > 0 {
			coverage = float64(covered) / float64(len(m.Ingredients))
		}
		matches = append(matches, pantryMatch{
			ID: m.ID, Name: m.Name, Category: m.Category, Area: firstNonEmpty(m.Area, m.Country),
			Uses: uses, Missing: missing, Coverage: float64(int(coverage*100+0.5)) / 100, Page: mealPageURL(m.ID),
		})
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if len(matches[i].Uses) != len(matches[j].Uses) {
			return len(matches[i].Uses) > len(matches[j].Uses)
		}
		if len(matches[i].Missing) != len(matches[j].Missing) {
			return len(matches[i].Missing) < len(matches[j].Missing)
		}
		return matches[i].Name < matches[j].Name
	})
	return matches
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func newNovelPantryCmd(flags *rootFlags) *cobra.Command {
	var flagHave, flagStaples, flagCategory, flagArea, dbPath string
	var flagMaxMissing, limit int
	cmd := &cobra.Command{
		Use:   "pantry",
		Short: "Rank every meal by how many of your on-hand ingredients it uses and list what is still missing.",
		Long: strings.Trim(`
Use this command when you start from ingredients you already have.
Do NOT use this command to find meals like a known meal; use 'similar' instead.
Do NOT use it for a random suggestion; use 'pick' instead.

Reads the local mirror (run 'themealdb-pp-cli sync' first). Meals are ranked
by how many of your --have ingredients they use, then by fewest missing.
A term matches whole words, plural-insensitive: "chicken" matches "Chicken
Breasts". Common staples (salt, pepper, water, oils) count as on hand unless
you pass --staples "".`, "\n"),
		Example: strings.Trim(`
  themealdb-pp-cli pantry --have chicken,garlic,rice
  themealdb-pp-cli pantry --have chicken,garlic,rice --max-missing 2 --agent
  themealdb-pp-cli pantry --have beef,potatoes --area British`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:happy-args": "--have=chicken,garlic"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "pantry")
			}
			have := splitCSV(flagHave)
			if len(have) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--have is required, e.g. --have chicken,garlic,rice"))
			}
			dbPath = resolveMealDBPath(dbPath)
			result := pantryResult{Have: have, Matches: []pantryMatch{}}
			if stop, err := missingMirror(cmd, flags, dbPath, result); stop {
				return err
			}
			meals, err := loadLocalMeals(cmd, flags, dbPath)
			if err != nil {
				return err
			}
			result.ScannedMeals = len(meals)
			matches := rankPantry(meals, have, splitCSV(flagStaples), flagMaxMissing, flagCategory, areaTerms(flagArea, loadAreaPairs(cmd, dbPath)))
			if limit > 0 && len(matches) > limit {
				matches = matches[:limit]
			}
			result.Matches = matches
			if len(matches) == 0 {
				result.Note = fmt.Sprintf("no synced meal uses %s within --max-missing %d; raise --max-missing or drop filters", strings.Join(have, ", "), flagMaxMissing)
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), result, flags)
			}
			w := cmd.OutOrStdout()
			if len(matches) == 0 {
				fmt.Fprintln(w, result.Note)
				return nil
			}
			for _, m := range matches {
				missing := "nothing else"
				if len(m.Missing) > 0 {
					missing = strings.Join(m.Missing, ", ")
				}
				fmt.Fprintf(w, "%s (#%s, %s)\n  uses: %s\n  missing: %s\n", m.Name, m.ID, firstNonEmpty(m.Area, m.Category), strings.Join(m.Uses, ", "), missing)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagHave, "have", "", "Comma-separated ingredients you have on hand (e.g. chicken,garlic,rice)")
	cmd.Flags().IntVar(&flagMaxMissing, "max-missing", 5, "Only show meals missing at most this many ingredients (-1 for no limit)")
	cmd.Flags().StringVar(&flagStaples, "staples", "salt,pepper,black pepper,water,oil,olive oil,vegetable oil", "Comma-separated staples assumed on hand (exact name match); pass \"\" to count everything")
	cmd.Flags().StringVar(&flagCategory, "category", "", "Only meals in this category (e.g. Seafood)")
	cmd.Flags().StringVar(&flagArea, "area", "", "Only meals from this area or country (e.g. Italian or Italy)")
	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum meals to return")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}
