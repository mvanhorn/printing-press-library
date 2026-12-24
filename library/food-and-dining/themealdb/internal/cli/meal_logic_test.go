// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"testing"
)

const sampleMeal = `{"idMeal":"1","strMeal":"Test Stew","strCategory":"Beef","strArea":null,"strCountry":"Belgium",
"strInstructions":"step 1\r\nBrown the beef.\r\n\r\n2. Add onions.","strIngredient1":"Beef","strMeasure1":"500g",
"strIngredient2":"","strMeasure2":"","strIngredient3":"Onions","strMeasure3":" ","strIngredient4":null}`

func TestParseMealPairsSlotsAndKeepsBlankMeasures(t *testing.T) {
	m, err := parseMeal(json.RawMessage(sampleMeal))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Ingredients) != 2 || m.Ingredients[0] != (ingredientLine{"Beef", "500g"}) || m.Ingredients[1] != (ingredientLine{"Onions", ""}) {
		t.Fatalf("ingredients = %#v", m.Ingredients)
	}
	if m.slotGaps != 1 || m.blankMeasures != 1 {
		t.Fatalf("slotGaps=%d blankMeasures=%d", m.slotGaps, m.blankMeasures)
	}
	steps := mealSteps(m.Instructions)
	if len(steps) != 2 || steps[0] != "Brown the beef." || steps[1] != "Add onions." {
		t.Fatalf("steps = %#v", steps)
	}
}

func TestIngredientMatches(t *testing.T) {
	cases := []struct {
		term, ing string
		want      bool
	}{
		{"chicken", "Chicken Breasts", true},
		{"eggs", "Egg", true},
		{"chicken breast", "Chicken", false},
		{"rice", "Rice Vinegar", true},
		{"rice", "Licorice", false},
	}
	for _, c := range cases {
		if got := ingredientMatches(c.term, c.ing); got != c.want {
			t.Errorf("ingredientMatches(%q,%q)=%v want %v", c.term, c.ing, got, c.want)
		}
	}
}

func TestParseMeasure(t *testing.T) {
	cases := []struct {
		in   string
		qty  float64
		unit string
		ok   bool
	}{
		{"1 1/2 cups", 1.5, "cup", true},
		{"200g", 200, "g", true},
		{"½ tsp", 0.5, "tsp", true},
		{"to taste", 0, "", false},
	}
	for _, c := range cases {
		q, u, ok := parseMeasure(c.in)
		if ok != c.ok || (ok && (q != c.qty || u != c.unit)) {
			t.Errorf("parseMeasure(%q) = %v %q %v", c.in, q, u, ok)
		}
	}
}

func TestAggregateShoppingSumsSameUnitAndSkipsHave(t *testing.T) {
	a := mealRecord{ID: "1", Name: "A", Ingredients: []ingredientLine{{"Butter", "2 tbsp"}, {"Salt", "pinch"}}}
	b := mealRecord{ID: "2", Name: "B", Ingredients: []ingredientLine{{"butter", "1 tbs"}, {"Flour", "1 cup"}, {"Flour", "100g"}}}
	items, skipped := aggregateShopping([]mealRecord{a, b}, []string{"salt"})
	if len(skipped) != 1 || skipped[0] != "Salt" {
		t.Fatalf("skipped = %v", skipped)
	}
	got := map[string]string{}
	for _, it := range items {
		got[it.Ingredient] = it.Total
	}
	if got["Butter"] != "3 tbsp" {
		t.Errorf("butter total = %q", got["Butter"])
	}
	if got["Flour"] != "" {
		t.Errorf("flour has mixed units and must not be summed, got %q", got["Flour"])
	}
}

func TestRankPantryOrdersByUsesAndRespectsMaxMissing(t *testing.T) {
	meals := []mealRecord{
		{ID: "1", Name: "Chicken Rice", Ingredients: []ingredientLine{{"Chicken", ""}, {"Rice", ""}, {"Salt", ""}}},
		{ID: "2", Name: "Chicken Pie", Ingredients: []ingredientLine{{"Chicken", ""}, {"Flour", ""}, {"Butter", ""}, {"Milk", ""}}},
		{ID: "3", Name: "Fruit Salad", Ingredients: []ingredientLine{{"Apple", ""}}},
	}
	got := rankPantry(meals, []string{"chicken", "rice"}, []string{"salt"}, 2, "", nil)
	if len(got) != 1 || got[0].ID != "1" || len(got[0].Missing) != 0 {
		t.Fatalf("got %#v", got)
	}
	all := rankPantry(meals, []string{"chicken", "rice"}, nil, -1, "", nil)
	if len(all) != 2 || all[0].ID != "1" {
		t.Fatalf("unbounded = %#v", all)
	}
}

func TestAreaTermsExpandsDemonymToCountry(t *testing.T) {
	terms := areaTerms("Belgian", [][2]string{{"Belgian", "Belgium"}, {"Dutch", "Netherlands"}})
	m := mealRecord{Country: "Belgium"}
	if !mealMatchesArea(m, terms) {
		t.Fatal("Belgian should match a meal with country Belgium")
	}
	if mealMatchesArea(mealRecord{Country: "Netherlands"}, terms) {
		t.Fatal("Belgian must not match Netherlands")
	}
}

func TestShoppingRangesNotSummed(t *testing.T) {
	if _, _, ok := parseMeasure("1-2 cloves"); ok {
		t.Fatal("range 1-2 cloves must not parse")
	}
	if _, _, ok := parseMeasure("2 to 3 cups"); ok {
		t.Fatal("range 2 to 3 cups must not parse")
	}
	if q, u, ok := parseMeasure("200g"); !ok || q != 200 || u != "g" {
		t.Fatalf("200g parsed as %v %q %v", q, u, ok)
	}
	meals := []mealRecord{
		{ID: "1", Name: "A", Ingredients: []ingredientLine{{Ingredient: "Garlic", Measure: "1-2 cloves"}}},
		{ID: "2", Name: "B", Ingredients: []ingredientLine{{Ingredient: "Garlic", Measure: "1-2 cloves"}}},
	}
	items, _ := aggregateShopping(meals, nil)
	if len(items) != 1 || items[0].Total != "" {
		t.Fatalf("range totals must stay unsummed, got %+v", items)
	}
}
