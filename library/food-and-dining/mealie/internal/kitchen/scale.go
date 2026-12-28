package kitchen

import (
	"math"
	"strconv"
	"strings"
	"unicode"
)

type ScaledLine struct {
	Section  string  `json:"section,omitempty"`
	Display  string  `json:"display"`
	Quantity float64 `json:"quantity,omitempty"`
	Unit     string  `json:"unit,omitempty"`
	Food     string  `json:"food,omitempty"`
	Note     string  `json:"note,omitempty"`
	Scaled   bool    `json:"scaled"`
}

func ServingsOf(recipe RecipeSummary) float64 {
	if recipe.RecipeServings > 0 {
		return recipe.RecipeServings
	}
	if recipe.RecipeYieldQuantity > 0 {
		return recipe.RecipeYieldQuantity
	}
	return 0
}

func FormatQuantity(quantity float64) string {
	return strconv.FormatFloat(math.Round(quantity*100)/100, 'f', -1, 64)
}

func LineText(item Ingredient) string {
	for _, candidate := range []string{item.Display, item.OriginalText, item.Note} {
		if text := strings.TrimSpace(candidate); text != "" {
			return text
		}
	}
	if item.ReferencedRecipe != nil {
		return item.ReferencedRecipe.Name
	}
	return ""
}

func UnitLabel(unit *Unit, quantity float64) string {
	if unit == nil {
		return ""
	}
	plural := quantity > 1
	if unit.UseAbbreviation && unit.Abbreviation != "" {
		if plural && unit.PluralAbbreviation != "" {
			return unit.PluralAbbreviation
		}
		return unit.Abbreviation
	}
	if plural && unit.PluralName != "" {
		return unit.PluralName
	}
	return unit.Name
}

func FoodLabel(food *Food, unit *Unit, quantity float64) string {
	if food == nil {
		return ""
	}
	if unit == nil && quantity > 1 && food.PluralName != "" {
		return food.PluralName
	}
	return food.Name
}

func joinParts(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			kept = append(kept, trimmed)
		}
	}
	return strings.Join(kept, " ")
}

func words(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) })
}

func noteCarriesName(item Ingredient) bool {
	if strings.TrimSpace(item.Note) == "" {
		return false
	}
	rebuilt := []string{item.Note}
	if unit := item.Unit; unit != nil {
		rebuilt = append(rebuilt, unit.Name, unit.PluralName, unit.Abbreviation, unit.PluralAbbreviation)
	}
	known := map[string]bool{}
	for _, word := range words(strings.Join(rebuilt, " ")) {
		known[word] = true
	}
	for _, word := range words(item.Display + " " + item.OriginalText) {
		if !known[word] {
			return false
		}
	}
	return true
}

func ScaleIngredients(items []Ingredient, factor float64) []ScaledLine {
	lines := make([]ScaledLine, 0, len(items))
	for _, item := range items {
		line := ScaledLine{Section: item.Title, Note: item.Note}
		quantity := item.Quantity * factor
		named := item.Food != nil || item.ReferencedRecipe != nil || noteCarriesName(item)
		if item.Quantity > 0 && named {
			line.Quantity = math.Round(quantity*100) / 100
			line.Scaled = true
		}
		line.Unit = UnitLabel(item.Unit, quantity)
		line.Food = FoodLabel(item.Food, item.Unit, quantity)
		switch {
		case factor == 1 || !line.Scaled:
			line.Display = LineText(item)
		default:
			name := line.Food
			if name == "" && item.ReferencedRecipe != nil {
				name = item.ReferencedRecipe.Name
			}
			line.Display = joinParts(FormatQuantity(quantity), line.Unit, name, item.Note)
		}
		if line.Display == "" && line.Section == "" {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}
