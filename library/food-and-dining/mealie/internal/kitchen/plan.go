package kitchen

import (
	"sort"
	"strings"
	"time"
)

const DateLayout = "2006-01-02"

type PlanDay struct {
	Date    string      `json:"date"`
	Weekday string      `json:"weekday"`
	Entries []PlanBrief `json:"entries"`
}

type PlanBrief struct {
	ID        int    `json:"id"`
	EntryType string `json:"type"`
	Name      string `json:"name"`
	Slug      string `json:"slug,omitempty"`
	Note      string `json:"note,omitempty"`
	Until     string `json:"until,omitempty"`
}

type RecipePortion struct {
	Recipe string
	Factor float64
	Items  []Ingredient
}

type MergedLine struct {
	Display  string   `json:"display"`
	Food     string   `json:"food,omitempty"`
	Unit     string   `json:"unit,omitempty"`
	Quantity float64  `json:"quantity,omitempty"`
	Recipes  []string `json:"recipes"`
}

func EntryName(entry PlanEntry) string {
	if entry.Recipe != nil && entry.Recipe.Name != "" {
		return entry.Recipe.Name
	}
	return entry.Title
}

func Covers(entry PlanEntry, day string) bool {
	if entry.EndDate == "" {
		return entry.Date == day
	}
	return entry.Date <= day && day <= entry.EndDate
}

func Week(start time.Time, days int, entries []PlanEntry) []PlanDay {
	result := make([]PlanDay, 0, days)
	for offset := range days {
		day := start.AddDate(0, 0, offset)
		planDay := PlanDay{Date: day.Format(DateLayout), Weekday: day.Weekday().String(), Entries: []PlanBrief{}}
		for _, entry := range entries {
			if !Covers(entry, planDay.Date) {
				continue
			}
			brief := PlanBrief{ID: entry.ID, EntryType: entry.EntryType, Name: EntryName(entry), Note: entry.Text, Until: entry.EndDate}
			if entry.Recipe != nil {
				brief.Slug = entry.Recipe.Slug
			}
			planDay.Entries = append(planDay.Entries, brief)
		}
		result = append(result, planDay)
	}
	return result
}

func MergeIngredients(portions []RecipePortion) []MergedLine {
	merged := map[string]*MergedLine{}
	order := make([]string, 0)
	foods := map[string]*Food{}
	units := map[string]*Unit{}
	times := map[string]float64{}
	for _, portion := range portions {
		for _, item := range portion.Items {
			text := LineText(item)
			if text == "" && item.Food == nil {
				continue
			}
			key := "text:" + strings.ToLower(text)
			if item.Food != nil {
				unitName := ""
				if item.Unit != nil {
					unitName = item.Unit.Name
				}
				key = "food:" + strings.ToLower(item.Food.Name) + "|" + strings.ToLower(unitName)
				foods[key] = item.Food
				units[key] = item.Unit
			}
			line, ok := merged[key]
			if !ok {
				line = &MergedLine{Display: text, Recipes: []string{}}
				merged[key] = line
				order = append(order, key)
			}
			if item.Food != nil {
				line.Quantity += item.Quantity * portion.Factor
			} else {
				times[key] += portion.Factor
			}
			if len(line.Recipes) == 0 || line.Recipes[len(line.Recipes)-1] != portion.Recipe {
				line.Recipes = append(line.Recipes, portion.Recipe)
			}
		}
	}
	lines := make([]MergedLine, 0, len(order))
	for _, key := range order {
		line := *merged[key]
		if food := foods[key]; food != nil {
			unit := units[key]
			line.Unit = UnitLabel(unit, line.Quantity)
			line.Food = FoodLabel(food, unit, line.Quantity)
			quantity := ""
			if line.Quantity > 0 {
				quantity = FormatQuantity(line.Quantity)
			}
			line.Display = joinParts(quantity, line.Unit, line.Food)
		} else if times[key] != 1 {
			line.Display += " (x" + FormatQuantity(times[key]) + ")"
		}
		lines = append(lines, line)
	}
	sort.SliceStable(lines, func(i, j int) bool { return sortKey(lines[i]) < sortKey(lines[j]) })
	return lines
}

func sortKey(line MergedLine) string {
	if line.Food != "" {
		return strings.ToLower(line.Food)
	}
	return strings.ToLower(line.Display)
}
