// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/themealdb/internal/store"
)

type countEntry struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type cuisineProfile struct {
	Area           string       `json:"area"`
	MealCount      int          `json:"meal_count"`
	Categories     []countEntry `json:"categories"`
	TopIngredients []countEntry `json:"top_ingredients"`
	Meals          []pickedMeal `json:"meals"`
	Note           string       `json:"note,omitempty"`
}

func sortedCounts(counts map[string]int, display map[string]string, top int) []countEntry {
	out := make([]countEntry, 0, len(counts))
	for k, c := range counts {
		out = append(out, countEntry{Name: display[k], Count: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	if top > 0 && len(out) > top {
		out = out[:top]
	}
	return out
}

// profileCuisine aggregates one area's meals: category mix and the
// ingredients used by the most meals (each meal counted once per ingredient).
func profileCuisine(meals []mealRecord, area string, terms map[string]bool, top int) cuisineProfile {
	p := cuisineProfile{Area: area, Categories: []countEntry{}, TopIngredients: []countEntry{}, Meals: []pickedMeal{}}
	cats, catNames := map[string]int{}, map[string]string{}
	ings, ingNames := map[string]int{}, map[string]string{}
	for _, m := range meals {
		if !mealMatchesArea(m, terms) {
			continue
		}
		p.MealCount++
		p.Meals = append(p.Meals, pickedMeal{ID: m.ID, Name: m.Name, Category: m.Category, Area: firstNonEmpty(m.Area, m.Country), Page: mealPageURL(m.ID)})
		if m.Category != "" {
			k := normIngredient(m.Category)
			cats[k]++
			catNames[k] = m.Category
		}
		seen := map[string]bool{}
		for _, line := range m.Ingredients {
			k := strings.Join(ingredientWords(line.Ingredient), " ")
			if seen[k] {
				continue
			}
			seen[k] = true
			ings[k]++
			if _, ok := ingNames[k]; !ok {
				ingNames[k] = line.Ingredient
			}
		}
	}
	p.Categories = sortedCounts(cats, catNames, 0)
	p.TopIngredients = sortedCounts(ings, ingNames, top)
	sort.Slice(p.Meals, func(i, j int) bool { return p.Meals[i].Name < p.Meals[j].Name })
	return p
}

func newNovelCuisineCmd(flags *rootFlags) *cobra.Command {
	var top int
	var dbPath string
	cmd := &cobra.Command{
		Use:   "cuisine [area]",
		Short: "See a cuisine's meal count, category mix and signature ingredients at a glance.",
		Long: strings.Trim(`
Use this command for an overview of one cuisine.
Do NOT use this command for random meals from that cuisine; use 'pick --area' instead.

Reads the local mirror (run 'themealdb-pp-cli sync' first). The area matches
either the cuisine name or the country (Moroccan or Morocco).`, "\n"),
		Example: strings.Trim(`
  themealdb-pp-cli cuisine Moroccan
  themealdb-pp-cli cuisine Italian --top 10 --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local", "pp:happy-args": "area=Italian"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "cuisine")
			}
			area := strings.TrimSpace(strings.Join(args, " "))
			if area == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("an area is required, e.g. cuisine Moroccan"))
			}
			dbPath = resolveMealDBPath(dbPath)
			if flags.dataSource != "local" && mirrorHasNoMeals(cmd, flags, dbPath) {
				// Without synced meals the local check cannot tell an unknown
				// area from an unsynced one, so confirm the area live.
				ctx, cancel := boundCtx(cmd.Context(), flags)
				known, liveErr := areaExistsLive(ctx, flags, area)
				cancel()
				if liveErr == nil && !known {
					return notFoundErr(fmt.Errorf("no meal is from %q; list valid names with 'themealdb-pp-cli areas'", area))
				}
			}
			if stop, err := missingMirror(cmd, flags, dbPath, cuisineProfile{Area: area, Categories: []countEntry{}, TopIngredients: []countEntry{}, Meals: []pickedMeal{}}); stop {
				return err
			}
			meals, err := loadLocalMeals(cmd, flags, dbPath)
			if err != nil {
				return err
			}
			p := profileCuisine(meals, area, areaTerms(area, loadAreaPairs(cmd, dbPath)), top)
			if p.MealCount == 0 && len(meals) > 0 {
				return notFoundErr(fmt.Errorf("no synced meal is from %q; list valid names with 'themealdb-pp-cli areas'", area))
			}
			if p.MealCount == 0 {
				p.Note = "the local mirror has no meals yet; run 'themealdb-pp-cli sync'"
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), p, flags)
			}
			w := cmd.OutOrStdout()
			if p.MealCount == 0 {
				fmt.Fprintln(w, p.Note)
				return nil
			}
			fmt.Fprintf(w, "%s: %d meals\n\nCategories:\n", area, p.MealCount)
			for _, c := range p.Categories {
				fmt.Fprintf(w, "  %-15s %d\n", c.Name, c.Count)
			}
			fmt.Fprintln(w, "\nSignature ingredients (meals using each):")
			for _, c := range p.TopIngredients {
				fmt.Fprintf(w, "  %-25s %d\n", c.Name, c.Count)
			}
			fmt.Fprintln(w, "\nMeals:")
			for _, m := range p.Meals {
				fmt.Fprintf(w, "  %s (#%s)\n", m.Name, m.ID)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&top, "top", 15, "How many signature ingredients to list")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}

// mirrorHasNoMeals reports whether the local mirror is missing or holds no meals.
func mirrorHasNoMeals(cmd *cobra.Command, flags *rootFlags, dbPath string) bool {
	if _, err := os.Stat(dbPath); err != nil {
		return true
	}
	db, err := store.OpenReadOnlyContext(cmd.Context(), dbPath)
	if err != nil {
		return true
	}
	defer db.Close()
	var n int
	if err := db.DB().QueryRowContext(cmd.Context(), `SELECT COUNT(*) FROM meals`).Scan(&n); err != nil {
		return true
	}
	return n == 0
}

// areaExistsLive asks the API whether any meal is filed under area, checking
// both the area name and its country form via filter.php.
func areaExistsLive(ctx context.Context, flags *rootFlags, area string) (bool, error) {
	c, err := flags.newClient()
	if err != nil {
		return false, err
	}
	raw, err := c.Get(ctx, "/filter.php", map[string]string{"a": area})
	if err != nil {
		return false, err
	}
	meals, err := decodeMealsEnvelope(raw)
	if err != nil {
		return false, err
	}
	return len(meals) > 0, nil
}
