// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cocktail

import (
	"encoding/json"
	"testing"
)

const margarita = `{"idDrink":"11007","strDrink":"Margarita","strTags":"IBA,ContemporaryClassic","strCategory":"Ordinary Drink","strAlcoholic":"Alcoholic","strGlass":"Cocktail glass","strInstructions":"Shake.","strInstructionsDE":"Schütteln.","strIngredient1":"Tequila","strMeasure1":"1 1/2 oz ","strIngredient2":"Triple sec","strMeasure2":"1/2 oz ","strIngredient3":"Lime juice","strMeasure3":"1 oz ","strIngredient4":"Salt","strMeasure4":null,"strIngredient5":null}`

func mustDrink(t *testing.T, s string) Drink {
	t.Helper()
	d, err := ParseDrink(json.RawMessage(s))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestParseDrink(t *testing.T) {
	d := mustDrink(t, margarita)
	if d.ID != "11007" || d.Name != "Margarita" || len(d.Ingredients) != 4 {
		t.Fatalf("unexpected drink: %+v", d)
	}
	if d.Ingredients[0].Measure != "1 1/2 oz" {
		t.Fatalf("measure not trimmed: %q", d.Ingredients[0].Measure)
	}
	if len(d.Tags) != 2 {
		t.Fatalf("tags: %v", d.Tags)
	}
	if got, lang := d.InstructionsFor("de"); got != "Schütteln." || lang != "de" {
		t.Fatalf("de instructions: %q %q", got, lang)
	}
	if got, lang := d.InstructionsFor("fr"); got != "Shake." || lang != "en" {
		t.Fatalf("fallback: %q %q", got, lang)
	}
	if _, err := ParseDrink(json.RawMessage(`{"strDrink":"x"}`)); err == nil {
		t.Fatal("expected error for missing id")
	}
}

func TestMakeableAndUnlock(t *testing.T) {
	d := mustDrink(t, margarita)
	other := mustDrink(t, `{"idDrink":"2","strDrink":"Gin Tonic","strIngredient1":"Gin","strIngredient2":"Tonic water"}`)
	drinks := []Drink{d, other}
	have := NormSet(append([]string{"tequila", "Triple_Sec", "lime juice"}, Staples...))
	got := Makeable(drinks, have, 0)
	if len(got) != 1 || got[0].Drink.Name != "Margarita" || len(got[0].Missing) != 0 {
		t.Fatalf("makeable: %+v", got)
	}
	none := Makeable(drinks, NormSet([]string{"vodka"}), 0)
	if len(none) != 0 {
		t.Fatalf("expected no makeable drinks, got %+v", none)
	}
	have2 := NormSet([]string{"gin", "tequila", "triple sec", "salt"})
	near := Makeable(drinks, have2, 1)
	if len(near) != 2 {
		t.Fatalf("near-miss: %+v", near)
	}
	ranks := RankUnlocks(drinks, have2)
	if len(ranks) != 2 || ranks[0].Unlocks != 1 {
		t.Fatalf("unlocks: %+v", ranks)
	}
}

func TestParseAndScaleMeasure(t *testing.T) {
	cases := []struct {
		in     string
		factor float64
		want   string
		ok     bool
	}{
		{"1 1/2 oz", 2, "3 oz", true},
		{"1/2 oz", 3, "1 1/2 oz", true},
		{"2 cl", 4, "8 cl", true},
		{"1-2 dashes", 2, "2-4 dash", true},
		{"2-3 oz", 6, "12-18 oz", true},
		{"2-4", 1, "2-4", true},
		{"Juice of 1/2", 2, "Juice of 1/2", false},
		{"Fill with", 1, "Fill with", false},
		{"", 4, "", true},
		{"3", 2, "6", true},
		{"2 or 3", 2, "4-6", true},
		{"1 - 2 oz", 2, "2-4 oz", true},
		{"1/2 - 3/4 cup", 2, "1-1 1/2 cup", true},
		{"nan oz", 2, "nan oz", false},
		{"1 Shot", 1, "1 Shot", true},
		{"3 parts", 2, "6 part", true},
	}
	for _, c := range cases {
		got, ok := ScaleMeasure(c.in, c.factor)
		if got != c.want || ok != c.ok {
			t.Errorf("ScaleMeasure(%q,%v)=%q,%v want %q,%v", c.in, c.factor, got, ok, c.want, c.ok)
		}
	}
	if q := ParseMeasure("1 oz"); !q.Parsed || q.Amount != 1 || q.Unit != "oz" {
		t.Errorf("ParseMeasure: %+v", q)
	}
	if v, ok := ParseAmount("1 1/2"); !ok || v != 1.5 {
		t.Errorf("ParseAmount: %v %v", v, ok)
	}
	if FormatAmount(0.75) != "3/4" || FormatAmount(2) != "2" {
		t.Errorf("FormatAmount mismatch")
	}
}

func TestNorm(t *testing.T) {
	if Norm(" Dry_Vermouth ") != "dry vermouth" {
		t.Fatal(Norm(" Dry_Vermouth "))
	}
	d := mustDrink(t, `{"idDrink":"3","strDrink":"Virgin","strAlcoholic":"Non alcoholic","strIngredient1":"Lime"}`)
	if !d.IsNonAlcoholic() {
		t.Fatal("expected non alcoholic")
	}
}

func TestNormSetCitrusCoversJuice(t *testing.T) {
	have := NormSet([]string{"Limes", "gin"})
	for _, want := range []string{"lime", "lime juice", "lime peel", "gin"} {
		if !have[want] {
			t.Errorf("NormSet missing %q", want)
		}
	}
	if have["lemon juice"] {
		t.Errorf("lime must not cover lemon juice")
	}
}

func TestRankUnlocksCountsCitrusAsOnePurchase(t *testing.T) {
	d := Drink{Name: "Citrus Gin", Ingredients: []Ingredient{{Name: "Gin"}, {Name: "Lime juice"}, {Name: "Lime peel"}}}
	got := RankUnlocks([]Drink{d}, NormSet([]string{"gin"}))
	if len(got) != 1 || got[0].Ingredient != "Lime" || got[0].Unlocks != 1 {
		t.Fatalf("RankUnlocks = %+v, want one Lime purchase unlocking Citrus Gin", got)
	}
	two := Drink{Name: "Two Short", Ingredients: []Ingredient{{Name: "Gin"}, {Name: "Lime juice"}, {Name: "Mint"}}}
	if got := RankUnlocks([]Drink{two}, NormSet([]string{"gin"})); len(got) != 0 {
		t.Fatalf("drink two purchases short must not rank: %+v", got)
	}
}
