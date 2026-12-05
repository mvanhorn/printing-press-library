// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

// Package cocktail normalizes TheCocktailDB drink records and implements the
// pure logic behind the bar-aware commands: ingredient matching, near-miss
// ranking, and measure scaling.
package cocktail

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Ingredient is one normalized ingredient/measure pair from a drink record.
type Ingredient struct {
	Name    string `json:"name"`
	Measure string `json:"measure,omitempty"`
}

// Drink is a normalized TheCocktailDB drink.
type Drink struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Category     string            `json:"category,omitempty"`
	Alcoholic    string            `json:"alcoholic,omitempty"`
	Glass        string            `json:"glass,omitempty"`
	IBA          string            `json:"iba,omitempty"`
	Tags         []string          `json:"tags,omitempty"`
	Thumbnail    string            `json:"thumbnail,omitempty"`
	Instructions string            `json:"instructions,omitempty"`
	Translations map[string]string `json:"-"`
	Ingredients  []Ingredient      `json:"ingredients"`
}

// Languages maps the --lang values to the TheCocktailDB instruction fields.
var Languages = map[string]string{
	"en":      "strInstructions",
	"es":      "strInstructionsES",
	"de":      "strInstructionsDE",
	"fr":      "strInstructionsFR",
	"it":      "strInstructionsIT",
	"zh-hans": "strInstructionsZH-HANS",
	"zh-hant": "strInstructionsZH-HANT",
}

// ParseDrink normalizes a raw drink JSON object.
func ParseDrink(raw json.RawMessage) (Drink, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return Drink{}, fmt.Errorf("decoding drink: %w", err)
	}
	str := func(k string) string {
		if v, ok := m[k].(string); ok {
			return strings.TrimSpace(v)
		}
		return ""
	}
	d := Drink{
		ID:           str("idDrink"),
		Name:         str("strDrink"),
		Category:     str("strCategory"),
		Alcoholic:    str("strAlcoholic"),
		Glass:        str("strGlass"),
		IBA:          str("strIBA"),
		Thumbnail:    str("strDrinkThumb"),
		Instructions: str("strInstructions"),
		Translations: map[string]string{},
		Ingredients:  make([]Ingredient, 0),
	}
	if d.ID == "" {
		return Drink{}, fmt.Errorf("drink record has no idDrink")
	}
	for lang, field := range Languages {
		if v := str(field); v != "" {
			d.Translations[lang] = v
		}
	}
	for _, t := range strings.Split(str("strTags"), ",") {
		if t = strings.TrimSpace(t); t != "" {
			d.Tags = append(d.Tags, t)
		}
	}
	for i := 1; i <= 15; i++ {
		name := str(fmt.Sprintf("strIngredient%d", i))
		if name == "" {
			continue
		}
		d.Ingredients = append(d.Ingredients, Ingredient{Name: name, Measure: str(fmt.Sprintf("strMeasure%d", i))})
	}
	return d, nil
}

// InstructionsFor returns instructions in lang, falling back to English.
func (d Drink) InstructionsFor(lang string) (string, string) {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if lang == "" {
		lang = "en"
	}
	if v, ok := d.Translations[lang]; ok && v != "" {
		return v, lang
	}
	return d.Instructions, "en"
}

// IsNonAlcoholic reports whether the drink is classified as non alcoholic.
func (d Drink) IsNonAlcoholic() bool {
	return Norm(d.Alcoholic) == "non alcoholic"
}

// Norm lowercases and collapses an ingredient, category, or glass name so
// "Dry_Vermouth", "dry vermouth" and " Dry  Vermouth " compare equal.
func Norm(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "_", " "))
	return strings.Join(strings.Fields(s), " ")
}

// Staples are ingredients assumed on hand unless --assume overrides them.
var Staples = []string{"ice", "water", "sugar", "salt"}

// citrus fruits whose juice and peel a recipe may list separately; having the
// fruit covers both.
var citrus = []string{"lime", "lemon", "orange", "grapefruit"}

// NormSet builds a normalized lookup set. A whole citrus fruit also covers its
// juice and peel ("lime" covers "lime juice" and "lime peel").
func NormSet(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, it := range items {
		n := Norm(it)
		if n == "" {
			continue
		}
		out[n] = true
		for _, c := range citrus {
			if n == c || n == c+"s" {
				out[c] = true
				out[c+" juice"] = true
				out[c+" peel"] = true
			}
		}
	}
	return out
}

// Missing returns the drink's distinct ingredients that are not in have.
func Missing(d Drink, have map[string]bool) []string {
	missing := make([]string, 0)
	seen := map[string]bool{}
	for _, ing := range d.Ingredients {
		n := Norm(ing.Name)
		if n == "" || have[n] || seen[n] {
			continue
		}
		seen[n] = true
		missing = append(missing, ing.Name)
	}
	return missing
}

// Match is a drink plus the ingredients it still needs.
type Match struct {
	Drink   Drink    `json:"drink"`
	Missing []string `json:"missing"`
}

// Makeable returns drinks missing at most maxMissing ingredients, fully
// makeable drinks first, then by name.
func Makeable(drinks []Drink, have map[string]bool, maxMissing int) []Match {
	out := make([]Match, 0)
	for _, d := range drinks {
		if len(d.Ingredients) == 0 {
			continue
		}
		miss := Missing(d, have)
		if len(miss) <= maxMissing {
			out = append(out, Match{Drink: d, Missing: miss})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if len(out[i].Missing) != len(out[j].Missing) {
			return len(out[i].Missing) < len(out[j].Missing)
		}
		return strings.ToLower(out[i].Drink.Name) < strings.ToLower(out[j].Drink.Name)
	})
	return out
}

// Unlock is one ingredient and the drinks it alone would complete.
type Unlock struct {
	Ingredient string   `json:"ingredient"`
	Unlocks    int      `json:"unlocks"`
	Drinks     []string `json:"drinks"`
}

// PurchaseFor maps a missing ingredient to what you would buy: citrus juice and
// peel map to the whole fruit (matching NormSet); anything else is itself.
// It returns the normalized key and a display label.
func PurchaseFor(ingredient string) (string, string) {
	n := Norm(ingredient)
	for _, c := range citrus {
		if n == c || n == c+"s" || n == c+" juice" || n == c+" peel" {
			return c, strings.ToUpper(c[:1]) + c[1:]
		}
	}
	return n, ingredient
}

// RankUnlocks counts, for every ingredient not in have, how many drinks would
// become fully makeable if only that purchase were added.
func RankUnlocks(drinks []Drink, have map[string]bool) []Unlock {
	byIng := map[string]*Unlock{}
	for _, d := range drinks {
		if len(d.Ingredients) == 0 {
			continue
		}
		// Count purchases, not ingredient names: a whole lime covers both
		// "lime juice" and "lime peel", the same rule NormSet applies to the bar.
		miss := Missing(d, have)
		purchases := map[string]string{}
		for _, m := range miss {
			key, label := PurchaseFor(m)
			if _, ok := purchases[key]; !ok {
				purchases[key] = label
			}
		}
		if len(purchases) != 1 {
			continue
		}
		var key, label string
		for k, l := range purchases {
			key, label = k, l
		}
		u, ok := byIng[key]
		if !ok {
			u = &Unlock{Ingredient: label, Drinks: make([]string, 0)}
			byIng[key] = u
		}
		u.Unlocks++
		u.Drinks = append(u.Drinks, d.Name)
	}
	out := make([]Unlock, 0, len(byIng))
	for _, u := range byIng {
		sort.Strings(u.Drinks)
		out = append(out, *u)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Unlocks != out[j].Unlocks {
			return out[i].Unlocks > out[j].Unlocks
		}
		return strings.ToLower(out[i].Ingredient) < strings.ToLower(out[j].Ingredient)
	})
	return out
}

// Quantity is a parsed measure: Amount of Unit, or unparsed Text.
type Quantity struct {
	Amount float64 `json:"amount,omitempty"`
	// Max is the upper bound of a range measure such as "2-3 oz"; 0 otherwise.
	Max    float64 `json:"max,omitempty"`
	Unit   string  `json:"unit,omitempty"`
	Text   string  `json:"text,omitempty"`
	Parsed bool    `json:"parsed"`
}

var unitAliases = map[string]string{
	"oz": "oz", "ounce": "oz", "ounces": "oz", "fl oz": "oz",
	"cl": "cl", "ml": "ml", "l": "l",
	"tsp": "tsp", "teaspoon": "tsp", "teaspoons": "tsp", "t": "tsp",
	"tblsp": "tbsp", "tbsp": "tbsp", "tablespoon": "tbsp", "tablespoons": "tbsp",
	"dash": "dash", "dashes": "dash",
	"shot": "shot", "shots": "shot", "jigger": "jigger", "jiggers": "jigger",
	"cup": "cup", "cups": "cup", "part": "part", "parts": "part",
	"drop": "drop", "drops": "drop", "splash": "splash", "slice": "slice", "slices": "slice",
	"wedge": "wedge", "wedges": "wedge", "sprig": "sprig", "sprigs": "sprig",
	"can": "can", "cans": "can", "bottle": "bottle", "bottles": "bottle",
	"pinch": "pinch", "twist": "twist", "piece": "piece", "pieces": "piece",
}

// ParseAmount parses "1", "1/2", "1 1/2" or "1.5". Ranges such as "1-2" are
// rejected here; ParseMeasure handles them so neither end is dropped.
func ParseAmount(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.Contains(s, "-") {
		return 0, false
	}
	parts := strings.Fields(s)
	if len(parts) > 2 {
		return 0, false
	}
	total := 0.0
	for _, p := range parts {
		v, ok := parseNumber(p)
		if !ok {
			return 0, false
		}
		total += v
	}
	return total, true
}

// parseNumber parses one decimal or fraction token. Words strconv accepts
// ("nan", "inf") and non-finite results are rejected.
func parseNumber(p string) (float64, bool) {
	if p == "" || !(p[0] >= '0' && p[0] <= '9' || p[0] == '.') {
		return 0, false
	}
	var v float64
	if nd := strings.SplitN(p, "/", 2); len(nd) == 2 {
		n, err1 := strconv.ParseFloat(nd[0], 64)
		d, err2 := strconv.ParseFloat(nd[1], 64)
		if err1 != nil || err2 != nil || d == 0 {
			return 0, false
		}
		v = n / d
	} else {
		f, err := strconv.ParseFloat(p, 64)
		if err != nil {
			return 0, false
		}
		v = f
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// leadingAmount parses up to two numeric tokens ("1", "1 1/2") from the start
// of tokens and reports how many it consumed.
func leadingAmount(tokens []string) (float64, int) {
	n := 0
	for n < len(tokens) && n < 2 {
		if _, ok := ParseAmount(tokens[n]); !ok {
			break
		}
		n++
	}
	if n == 0 {
		return 0, 0
	}
	amt, ok := ParseAmount(strings.Join(tokens[:n], " "))
	if !ok {
		return 0, 0
	}
	return amt, n
}

// unitFor normalizes the text after the amount to a unit.
func unitFor(rest string) string {
	if u, ok := unitAliases[rest]; ok {
		return u
	}
	return rest
}

// ParseMeasure parses a free-text measure like "1 1/2 oz", "2 cl", or a range
// ("2-3 oz", "2 or 3", "1 - 2 oz"). Measures without a leading number are
// returned unparsed.
func ParseMeasure(measure string) Quantity {
	m := strings.TrimSpace(measure)
	if m == "" {
		return Quantity{}
	}
	tokens := strings.Fields(strings.ToLower(m))
	if lo, hi, ok := parseRange(tokens[0]); ok {
		return Quantity{Amount: lo, Max: hi, Unit: unitFor(strings.Join(tokens[1:], " ")), Parsed: true}
	}
	amt, n := leadingAmount(tokens)
	if n == 0 {
		return Quantity{Text: m}
	}
	rest := tokens[n:]
	if len(rest) >= 2 && (rest[0] == "-" || rest[0] == "or" || rest[0] == "to") {
		hi, k := leadingAmount(rest[1:])
		if k == 0 || hi < amt {
			return Quantity{Text: m}
		}
		return Quantity{Amount: amt, Max: hi, Unit: unitFor(strings.Join(rest[1+k:], " ")), Parsed: true}
	}
	if len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
		// "1 -2 oz" style ranges or stray dashes: do not guess.
		return Quantity{Text: m}
	}
	return Quantity{Amount: amt, Unit: unitFor(strings.Join(rest, " ")), Parsed: true}
}

// parseRange parses a range token such as "2-3" or "1/2-1".
func parseRange(tok string) (float64, float64, bool) {
	parts := strings.SplitN(tok, "-", 2)
	if len(parts) != 2 {
		return 0, 0, false
	}
	lo, ok1 := ParseAmount(parts[0])
	hi, ok2 := ParseAmount(parts[1])
	if !ok1 || !ok2 || hi < lo {
		return 0, 0, false
	}
	return lo, hi, true
}

// FormatAmount renders an amount with common fractions.
func FormatAmount(v float64) string {
	whole := math.Floor(v)
	frac := v - whole
	fracs := []struct {
		v float64
		s string
	}{{0, ""}, {0.25, "1/4"}, {1.0 / 3, "1/3"}, {0.5, "1/2"}, {2.0 / 3, "2/3"}, {0.75, "3/4"}, {1, ""}}
	for _, f := range fracs {
		if math.Abs(frac-f.v) < 0.02 {
			if f.v == 1 {
				whole++
			}
			switch {
			case f.s == "" && whole == 0 && v > 0:
				return strconv.FormatFloat(math.Round(v*1000)/1000, 'f', -1, 64)
			case f.s == "" && whole == 0:
				return "0"
			case f.s == "":
				return strconv.FormatFloat(whole, 'f', -1, 64)
			case whole == 0:
				return f.s
			default:
				return strconv.FormatFloat(whole, 'f', -1, 64) + " " + f.s
			}
		}
	}
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
}

// ScaleMeasure multiplies a free-text measure by factor. Unparseable measures
// are returned unchanged with scaled=false; an empty measure has nothing to
// scale and reports scaled=true.
func ScaleMeasure(measure string, factor float64) (string, bool) {
	if strings.TrimSpace(measure) == "" {
		return "", true
	}
	q := ParseMeasure(measure)
	if !q.Parsed {
		return measure, false
	}
	if factor == 1 {
		// Nothing to scale; keep the source text exactly as written.
		return strings.TrimSpace(measure), true
	}
	out := FormatAmount(q.Amount * factor)
	if q.Max > 0 {
		out += "-" + FormatAmount(q.Max*factor)
	}
	if q.Unit != "" {
		out += " " + q.Unit
	}
	return out, true
}
