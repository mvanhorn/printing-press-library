// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/themealdb/internal/store"
)

// ingredientLine is one paired ingredient slot from a TheMealDB meal record.
type ingredientLine struct {
	Ingredient string `json:"ingredient"`
	Measure    string `json:"measure"`
}

// mealRecord is a full TheMealDB meal with the 20 numbered ingredient and
// measure slots zipped into ordered pairs.
type mealRecord struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	Category     string           `json:"category,omitempty"`
	Area         string           `json:"area,omitempty"`
	Country      string           `json:"country,omitempty"`
	Tags         []string         `json:"tags,omitempty"`
	Thumb        string           `json:"thumbnail,omitempty"`
	Youtube      string           `json:"youtube,omitempty"`
	Source       string           `json:"source,omitempty"`
	Instructions string           `json:"-"`
	Ingredients  []ingredientLine `json:"ingredients"`
	// slotGaps counts empty ingredient slots that sit before a filled slot.
	slotGaps int
	// blankMeasures counts filled ingredients with no measure.
	blankMeasures int
}

func mealString(obj map[string]any, key string) string {
	v, ok := obj[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

// parseMeal decodes one raw meal object. Ingredient slots are kept in slot
// order; empty ingredient slots are dropped and blank measures are kept blank
// (never invented).
func parseMeal(raw json.RawMessage) (mealRecord, error) {
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return mealRecord{}, fmt.Errorf("decoding meal: %w", err)
	}
	m := mealRecord{
		ID:           mealString(obj, "idMeal"),
		Name:         mealString(obj, "strMeal"),
		Category:     mealString(obj, "strCategory"),
		Area:         mealString(obj, "strArea"),
		Country:      mealString(obj, "strCountry"),
		Thumb:        mealString(obj, "strMealThumb"),
		Youtube:      mealString(obj, "strYoutube"),
		Source:       mealString(obj, "strSource"),
		Instructions: mealString(obj, "strInstructions"),
		Ingredients:  []ingredientLine{},
	}
	for _, tag := range strings.Split(mealString(obj, "strTags"), ",") {
		if tag = strings.TrimSpace(tag); tag != "" {
			m.Tags = append(m.Tags, tag)
		}
	}
	pendingGap := 0
	for i := 1; i <= 20; i++ {
		ing := mealString(obj, "strIngredient"+strconv.Itoa(i))
		if ing == "" {
			pendingGap++
			continue
		}
		m.slotGaps += pendingGap
		pendingGap = 0
		measure := mealString(obj, "strMeasure"+strconv.Itoa(i))
		if measure == "" {
			m.blankMeasures++
		}
		m.Ingredients = append(m.Ingredients, ingredientLine{Ingredient: ing, Measure: measure})
	}
	return m, nil
}

var stepLabelRE = regexp.MustCompile(`(?i)^(step\s*\d+[.:)]?|\d+[.)])$`)
var leadingStepRE = regexp.MustCompile(`(?i)^(step\s*\d+[.:)]?\s+|\d+[.)]\s+)`)

// mealSteps splits instructions into numbered steps, dropping blank lines and
// bare "step 1" labels the database sometimes stores on their own line.
func mealSteps(instructions string) []string {
	steps := []string{}
	normalized := strings.ReplaceAll(instructions, "\r\n", "\n")
	for _, line := range strings.Split(normalized, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || stepLabelRE.MatchString(line) {
			continue
		}
		line = strings.TrimSpace(leadingStepRE.ReplaceAllString(line, ""))
		if line != "" {
			steps = append(steps, line)
		}
	}
	return steps
}

func mealPageURL(id string) string {
	return "https://www.themealdb.com/meal/" + id
}

var spaceRE = regexp.MustCompile(`\s+`)

// normIngredient folds an ingredient name for matching: lowercase, trimmed,
// single-spaced, underscores treated as spaces.
func normIngredient(s string) string {
	s = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(s, "_", " ")))
	return spaceRE.ReplaceAllString(s, " ")
}

// singular folds a word to a plural-insensitive stem: drop a trailing "s"
// (not "ss"), then a trailing "e", and map a trailing "y" to "i". Both forms
// of a pair land on the same stem: chillies/chilli -> chilli, cookies/cookie
// -> cooki, tomatoes/tomato -> tomato, berries/berry -> berri.
func singular(word string) string {
	if len(word) <= 3 {
		return word
	}
	if strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") {
		word = strings.TrimSuffix(word, "s")
	}
	if len(word) > 3 && strings.HasSuffix(word, "e") {
		word = strings.TrimSuffix(word, "e")
	}
	if len(word) > 3 && strings.HasSuffix(word, "y") {
		word = strings.TrimSuffix(word, "y") + "i"
	}
	return word
}

// ingredientExact reports whether two ingredient names fold to the same
// words, e.g. "Salt" and "salt" but not "Salt Cod".
func ingredientExact(a, b string) bool {
	return strings.Join(ingredientWords(a), " ") == strings.Join(ingredientWords(b), " ")
}

func ingredientWords(s string) []string {
	words := strings.Fields(normIngredient(s))
	for i, w := range words {
		words[i] = singular(w)
	}
	return words
}

// ingredientMatches reports whether a user term (e.g. "chicken") covers a
// recipe ingredient (e.g. "Chicken Breasts"): every word of the term must
// appear as a whole word in the ingredient, plural-insensitive.
func ingredientMatches(term, ingredient string) bool {
	termWords := ingredientWords(term)
	if len(termWords) == 0 {
		return false
	}
	have := map[string]bool{}
	for _, w := range ingredientWords(ingredient) {
		have[w] = true
	}
	for _, w := range termWords {
		if !have[w] {
			return false
		}
	}
	return true
}

func splitCSV(s string) []string {
	out := []string{}
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// areaTerms expands an area or country name into every equivalent name using
// the synced area list (strArea <-> strCountry), so "Belgian" also matches
// meals tagged only with country "Belgium".
func areaTerms(area string, pairs [][2]string) map[string]bool {
	a := normIngredient(area)
	terms := map[string]bool{}
	if a == "" {
		return terms
	}
	terms[a] = true
	for _, p := range pairs {
		if normIngredient(p[0]) == a || normIngredient(p[1]) == a {
			terms[normIngredient(p[0])] = true
			if p[1] != "" {
				terms[normIngredient(p[1])] = true
			}
		}
	}
	return terms
}

// mealMatchesArea matches strArea or strCountry against the expanded terms.
func mealMatchesArea(m mealRecord, terms map[string]bool) bool {
	return len(terms) > 0 && (terms[normIngredient(m.Area)] || terms[normIngredient(m.Country)])
}

// loadAreaPairs reads (area, country) pairs from the synced areas list. A
// missing or empty list yields no pairs; matching then falls back to the
// literal name.
func loadAreaPairs(cmd *cobra.Command, dbPath string) [][2]string {
	db, err := store.OpenReadOnlyContext(cmd.Context(), dbPath)
	if err != nil {
		return nil
	}
	defer db.Close()
	rows, err := db.DB().QueryContext(cmd.Context(), `SELECT data FROM resources WHERE resource_type = 'areas'`)
	if err != nil {
		return nil
	}
	var raws []string
	for rows.Next() {
		var data string
		if rows.Scan(&data) == nil {
			raws = append(raws, data)
		}
	}
	iterErr := rows.Err()
	closeErr := rows.Close()
	if iterErr != nil || closeErr != nil {
		return nil
	}
	pairs := [][2]string{}
	for _, raw := range raws {
		var obj map[string]any
		if json.Unmarshal([]byte(raw), &obj) == nil {
			if a := mealString(obj, "strArea"); a != "" {
				pairs = append(pairs, [2]string{a, mealString(obj, "strCountry")})
			}
		}
	}
	return pairs
}

func mealMatchesCategory(m mealRecord, category string) bool {
	return normIngredient(m.Category) == normIngredient(category)
}

func mealHasIngredient(m mealRecord, term string) bool {
	for _, line := range m.Ingredients {
		if ingredientMatches(term, line.Ingredient) {
			return true
		}
	}
	return false
}

func resolveMealDBPath(dbPath string) string {
	if dbPath == "" {
		return defaultDBPath("themealdb-pp-cli")
	}
	return dbPath
}

// missingMirror prints the sync hint and an empty JSON result when the local
// mirror file does not exist yet. It returns true when the caller should stop.
func missingMirror(cmd *cobra.Command, flags *rootFlags, dbPath string, empty any) (bool, error) {
	if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
		fmt.Fprintf(cmd.ErrOrStderr(), "no local mirror at %s\nrun: themealdb-pp-cli sync --db %s\n", dbPath, dbPath)
		if !wantsHumanTable(cmd.OutOrStdout(), flags) {
			return true, printJSONFiltered(cmd.OutOrStdout(), empty, flags)
		}
		return true, nil
	}
	return false, nil
}

// loadLocalMeals reads every synced meal from the local mirror. Rows are
// drained before returning so no follow-up query runs on an open cursor.
func loadLocalMeals(cmd *cobra.Command, flags *rootFlags, dbPath string) ([]mealRecord, error) {
	db, err := store.OpenReadOnlyContext(cmd.Context(), dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening local mirror: %w", err)
	}
	defer db.Close()
	if !hintIfUnsynced(cmd, db, "meals") {
		hintIfStale(cmd, db, "meals", flags.maxAge)
	}
	rows, err := db.DB().QueryContext(cmd.Context(), `SELECT data FROM meals`)
	if err != nil {
		if syncHintMissingTable(err) {
			return []mealRecord{}, nil
		}
		return nil, fmt.Errorf("reading meals: %w", err)
	}
	var raws []json.RawMessage
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			_ = rows.Close()
			return nil, err
		}
		raws = append(raws, json.RawMessage(data))
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("reading meals: %w", err)
	}
	meals := make([]mealRecord, 0, len(raws))
	seen := map[string]bool{}
	for _, raw := range raws {
		m, err := parseMeal(raw)
		// Skip non-meal envelopes, duplicates, and summary-only rows (for
		// example filter.php results cached by 'meals filter'), which carry no
		// ingredients or instructions and would read as empty recipes.
		if err != nil || m.ID == "" || !isNumericID(m.ID) || seen[m.ID] {
			continue
		}
		if len(m.Ingredients) == 0 && m.Instructions == "" {
			continue
		}
		seen[m.ID] = true
		meals = append(meals, m)
	}
	sort.Slice(meals, func(i, j int) bool { return meals[i].ID < meals[j].ID })
	return meals, nil
}

// fetchMealLive looks a meal up by numeric ID over the API.
func fetchMealLive(ctx context.Context, flags *rootFlags, id string) (mealRecord, bool, error) {
	c, err := flags.newClient()
	if err != nil {
		return mealRecord{}, false, err
	}
	raw, err := c.Get(ctx, "/lookup.php", map[string]string{"i": id})
	if err != nil {
		return mealRecord{}, false, err
	}
	meals, err := decodeMealsEnvelope(raw)
	if err != nil {
		return mealRecord{}, false, err
	}
	if len(meals) == 0 {
		return mealRecord{}, false, nil
	}
	m, err := parseMeal(meals[0])
	return m, err == nil && m.ID != "", err
}

// searchMealLive searches by name and prefers an exact case-insensitive name
// match over the first partial match.
func searchMealLive(ctx context.Context, flags *rootFlags, name string) (mealRecord, bool, error) {
	c, err := flags.newClient()
	if err != nil {
		return mealRecord{}, false, err
	}
	raw, err := c.Get(ctx, "/search.php", map[string]string{"s": name})
	if err != nil {
		return mealRecord{}, false, err
	}
	meals, err := decodeMealsEnvelope(raw)
	if err != nil {
		return mealRecord{}, false, err
	}
	var first *mealRecord
	for _, rawMeal := range meals {
		m, err := parseMeal(rawMeal)
		if err != nil || m.ID == "" {
			continue
		}
		if strings.EqualFold(m.Name, strings.TrimSpace(name)) {
			return m, true, nil
		}
		if first == nil {
			mm := m
			first = &mm
		}
	}
	if first == nil {
		return mealRecord{}, false, nil
	}
	return *first, true, nil
}

func isNumericID(s string) bool {
	if s == "" {
		return false
	}
	_, err := strconv.Atoi(s)
	return err == nil
}

func writeLines(w io.Writer, lines ...string) {
	for _, l := range lines {
		fmt.Fprintln(w, l)
	}
}
