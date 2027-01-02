// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source auto

package cli

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/spf13/cobra"
)

type shoppingMeasure struct {
	MealID  string `json:"meal_id"`
	Meal    string `json:"meal"`
	Measure string `json:"measure"`
}

type shoppingItem struct {
	Ingredient string            `json:"ingredient"`
	Total      string            `json:"total,omitempty"`
	Measures   []shoppingMeasure `json:"measures"`
}

type shoppingFailure struct {
	MealID string `json:"meal_id"`
	Error  string `json:"error"`
}

type shoppingList struct {
	Meals         []map[string]string `json:"meals"`
	Items         []shoppingItem      `json:"items"`
	Skipped       []string            `json:"skipped_have"`
	FetchFailures []shoppingFailure   `json:"fetch_failures,omitempty"`
}

var unicodeFractions = map[string]float64{"½": 0.5, "¼": 0.25, "¾": 0.75, "⅓": 1.0 / 3, "⅔": 2.0 / 3, "⅛": 0.125}

var measureRE = regexp.MustCompile(`^\s*(\d+\s+\d+/\d+|\d+/\d+|\d+(?:\.\d+)?)?\s*([½¼¾⅓⅔⅛])?\s*(.*)$`)

// parseMeasure splits a free-text measure like "1 1/2 cups" or "200g" into a
// quantity and a normalized unit. ok is false when no leading number exists.
func parseMeasure(measure string) (qty float64, unit string, ok bool) {
	m := measureRE.FindStringSubmatch(strings.TrimSpace(measure))
	if m == nil || (m[1] == "" && m[2] == "") {
		return 0, "", false
	}
	if m[1] != "" {
		num := m[1]
		if strings.Contains(num, " ") {
			parts := strings.Fields(num)
			whole, _ := strconv.ParseFloat(parts[0], 64)
			qty = whole
			num = parts[1]
		}
		if strings.Contains(num, "/") {
			fr := strings.SplitN(num, "/", 2)
			a, _ := strconv.ParseFloat(fr[0], 64)
			b, _ := strconv.ParseFloat(fr[1], 64)
			if b == 0 {
				return 0, "", false
			}
			qty += a / b
		} else {
			v, _ := strconv.ParseFloat(num, 64)
			qty += v
		}
	}
	if m[2] != "" {
		qty += unicodeFractions[m[2]]
	}
	// Only amounts whose whole text is understood are summable: ranges
	// ("1-2 cloves", "2 to 3 cups") and other free text stay unparsed.
	rest := strings.TrimSpace(m[3])
	if rest != "" {
		first := strings.ToLower(strings.Fields(rest)[0])
		r := []rune(rest)[0]
		if !unicode.IsLetter(r) || first == "to" || first == "or" {
			return 0, "", false
		}
	}
	unit = normalizeUnit(m[3])
	if !summableUnit(unit) {
		return 0, "", false
	}
	return qty, unit, true
}

var unitAliases = map[string]string{
	"g": "g", "gram": "g", "grams": "g", "gr": "g",
	"kg": "kg", "ml": "ml", "l": "l", "litre": "l", "liter": "l",
	"tsp": "tsp", "tsps": "tsp", "teaspoon": "tsp", "teaspoons": "tsp",
	"tbsp": "tbsp", "tbs": "tbsp", "tbls": "tbsp", "tblsp": "tbsp", "tablespoon": "tbsp", "tablespoons": "tbsp",
	"cup": "cup", "cups": "cup", "oz": "oz", "lb": "lb", "lbs": "lb", "pound": "lb", "pounds": "lb",
	"clove": "clove", "cloves": "clove", "": "",
}

// isCanonicalUnit reports whether unit is one of the normalized kitchen units
// (or a bare count), so a measure can be re-rendered without losing detail.
func isCanonicalUnit(unit string) bool {
	for _, canon := range unitAliases {
		if unit == canon {
			return true
		}
	}
	return false
}

// normalizeUnit maps a measure's unit text to its canonical kitchen unit only
// when the whole text is one unit alias ("cups", "Tbsp."). Anything longer,
// such as "cup plus 2 tbsp" or "can (400g)", is returned lowercased and
// intact so no part of the amount is silently dropped.
func normalizeUnit(rest string) string {
	rest = strings.ToLower(strings.TrimSpace(rest))
	if canon, ok := unitAliases[strings.TrimSuffix(rest, ".")]; ok {
		return canon
	}
	return rest
}

// summableUnit reports whether amounts with this unit can be added together:
// a canonical unit, or a single plain word such as "large" or "pinch".
// Compound text ("cup plus 2 tbsp", "can (400g)") is never summed.
func summableUnit(unit string) bool {
	if isCanonicalUnit(unit) {
		return true
	}
	if len(strings.Fields(unit)) != 1 {
		return false
	}
	for _, r := range unit {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

var displayFractions = []struct {
	value float64
	text  string
}{{0.125, "1/8"}, {0.25, "1/4"}, {1.0 / 3, "1/3"}, {0.5, "1/2"}, {2.0 / 3, "2/3"}, {0.75, "3/4"}}

// formatQty renders a summed quantity, preferring kitchen fractions
// ("1 1/2") over decimals when the remainder is a common fraction.
func formatQty(q float64) string {
	whole := int64(q)
	rem := q - float64(whole)
	if rem < 0.01 {
		return strconv.FormatInt(whole, 10)
	}
	for _, f := range displayFractions {
		if rem > f.value-0.01 && rem < f.value+0.01 {
			if whole == 0 {
				return f.text
			}
			return strconv.FormatInt(whole, 10) + " " + f.text
		}
	}
	return strconv.FormatFloat(q, 'f', 2, 64)
}

// aggregateShopping groups ingredients across meals by normalized name and sums
// quantities only when every measure for that ingredient parses to one unit.
func aggregateShopping(meals []mealRecord, have []string) ([]shoppingItem, []string) {
	type bucket struct {
		display  string
		measures []shoppingMeasure
	}
	buckets := map[string]*bucket{}
	order := []string{}
	skipped := map[string]bool{}
	for _, meal := range meals {
		for _, line := range meal.Ingredients {
			key := strings.Join(ingredientWords(line.Ingredient), " ")
			covered := false
			for _, h := range have {
				if ingredientMatches(h, line.Ingredient) {
					covered = true
					break
				}
			}
			if covered {
				skipped[line.Ingredient] = true
				continue
			}
			b, ok := buckets[key]
			if !ok {
				b = &bucket{display: line.Ingredient}
				buckets[key] = b
				order = append(order, key)
			}
			b.measures = append(b.measures, shoppingMeasure{MealID: meal.ID, Meal: meal.Name, Measure: line.Measure})
		}
	}
	sort.Strings(order)
	items := make([]shoppingItem, 0, len(order))
	for _, key := range order {
		b := buckets[key]
		item := shoppingItem{Ingredient: b.display, Measures: b.measures}
		var sum float64
		unit := ""
		summable := true
		for i, ms := range b.measures {
			q, u, ok := parseMeasure(ms.Measure)
			if !ok || (i > 0 && u != unit) {
				summable = false
				break
			}
			unit = u
			sum += q
		}
		switch {
		case len(b.measures) == 1 && strings.TrimSpace(b.measures[0].Measure) == "":
			// The recipe gives no amount; say so rather than dropping the total.
			item.Total = "unspecified"
		case len(b.measures) == 1 && summable && isCanonicalUnit(unit):
			// Render single-recipe totals the same way as summed ones
			// ("200 g", not "200g") so totals compare at a glance.
			item.Total = strings.TrimSpace(formatQty(sum) + " " + unit)
		case len(b.measures) == 1:
			item.Total = strings.TrimSpace(b.measures[0].Measure)
		case summable && len(b.measures) > 0:
			item.Total = strings.TrimSpace(formatQty(sum) + " " + unit)
		}
		items = append(items, item)
	}
	skippedList := make([]string, 0, len(skipped))
	for s := range skipped {
		skippedList = append(skippedList, s)
	}
	sort.Strings(skippedList)
	return items, skippedList
}

func newNovelShoppingListCmd(flags *rootFlags) *cobra.Command {
	var flagHave string
	var dbPath string
	cmd := &cobra.Command{
		Use:   "shopping-list [meal-id...]",
		Short: "Combine ingredients for several meals into one list, summing matching units and skipping what you already have.",
		Long: strings.Trim(`
Use this command to combine ingredients for several meals.
Do NOT use this command to view one recipe; use 'recipe' instead.

Meals are read from the local mirror when synced, otherwise looked up live.
Quantities are summed only when every measure for an ingredient shares one
parseable unit; otherwise each meal's measure is listed as written.`, "\n"),
		Example: strings.Trim(`
  themealdb-pp-cli shopping-list 53138 53187
  themealdb-pp-cli shopping-list 53138 53187 --have salt --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "auto", "pp:happy-args": "meal-id=52772;--have=salt"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "shopping-list")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one meal ID is required, e.g. shopping-list 53138 53187"))
			}
			for _, id := range args {
				if !isNumericID(id) {
					return usageErr(fmt.Errorf("meal ID %q is not numeric; find IDs with 'meals search --name <dish>'", id))
				}
			}
			dbPath = resolveMealDBPath(dbPath)
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			local := map[string]mealRecord{}
			if flags.dataSource != "live" {
				if _, err := os.Stat(dbPath); err == nil {
					if meals, err := loadLocalMeals(cmd, flags, dbPath); err == nil {
						for _, m := range meals {
							local[m.ID] = m
						}
					}
				}
			}
			result := shoppingList{Meals: []map[string]string{}}
			var meals []mealRecord
			seen := map[string]bool{}
			var firstFetchErr error
			for _, id := range args {
				if seen[id] {
					continue
				}
				seen[id] = true
				if m, ok := local[id]; ok {
					meals = append(meals, m)
					continue
				}
				if flags.dataSource == "local" {
					result.FetchFailures = append(result.FetchFailures, shoppingFailure{MealID: id, Error: "not in local mirror"})
					continue
				}
				m, found, err := fetchMealLive(ctx, flags, id)
				switch {
				case err != nil:
					if firstFetchErr == nil {
						firstFetchErr = err
					}
					result.FetchFailures = append(result.FetchFailures, shoppingFailure{MealID: id, Error: err.Error()})
				case !found:
					result.FetchFailures = append(result.FetchFailures, shoppingFailure{MealID: id, Error: "no meal with this ID"})
				default:
					meals = append(meals, m)
				}
			}
			if len(meals) == 0 && firstFetchErr != nil {
				return classifyAPIError(cmd.OutOrStdout(), firstFetchErr, flags)
			}
			if len(meals) == 0 {
				return notFoundErr(fmt.Errorf("none of the meal IDs could be loaded (%d failed)", len(result.FetchFailures)))
			}
			if len(result.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d meals could not be loaded; list covers the remaining %d\n", len(result.FetchFailures), len(seen), len(meals))
			}
			for _, m := range meals {
				result.Meals = append(result.Meals, map[string]string{"id": m.ID, "name": m.Name})
			}
			result.Items, result.Skipped = aggregateShopping(meals, splitCSV(flagHave))
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), result, flags)
			}
			w := cmd.OutOrStdout()
			names := []string{}
			for _, m := range meals {
				names = append(names, m.Name)
			}
			fmt.Fprintf(w, "Shopping list for: %s\n\n", strings.Join(names, ", "))
			for _, item := range result.Items {
				if item.Total != "" {
					fmt.Fprintf(w, "  [ ] %s: %s\n", item.Ingredient, item.Total)
					continue
				}
				parts := []string{}
				for _, ms := range item.Measures {
					measure := ms.Measure
					if measure == "" {
						measure = "(no measure)"
					}
					parts = append(parts, measure)
				}
				fmt.Fprintf(w, "  [ ] %s: %s\n", item.Ingredient, strings.Join(parts, " + "))
			}
			if len(result.Skipped) > 0 {
				fmt.Fprintf(w, "\nAlready have: %s\n", strings.Join(result.Skipped, ", "))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagHave, "have", "", "Comma-separated ingredients you already have; matching lines are left off the list (e.g. salt,pepper)")
	cmd.Flags().StringVar(&dbPath, "db", "", "SQLite database file path (default: resolved data directory data.db)")
	return cmd
}
