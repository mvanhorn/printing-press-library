// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/thecocktaildb/internal/cocktail"
)

type stubRT struct{ body string }

func (s stubRT) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(s.body))}, nil
}

func TestEmptyResultTransportNormalizes(t *testing.T) {
	cases := map[string]string{
		`{"drinks":"no data found"}`:   `{"drinks":[]}`,
		`{"drinks":null}`:              `{"drinks":[]}`,
		`{"ingredients":null}`:         `{"ingredients":[]}`,
		`{"drinks":[{"idDrink":"1"}]}`: `{"drinks":[{"idDrink":"1"}]}`,
	}
	for in, want := range cases {
		rt := emptyResultTransport{base: stubRT{body: in}}
		req, _ := http.NewRequest(http.MethodGet, "https://example.test/filter.php", nil)
		resp, err := rt.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(resp.Body)
		if string(got) != want {
			t.Errorf("%s -> %s, want %s", in, got, want)
		}
	}
}

func TestDrinksFromEnvelope(t *testing.T) {
	items, err := drinksFromEnvelope(json.RawMessage(`{"drinks":"no data found"}`))
	if err != nil || len(items) != 0 {
		t.Fatalf("legacy string: %v %v", items, err)
	}
	items, err = drinksFromEnvelope(json.RawMessage(`{"drinks":[{"idDrink":"1","strDrink":"A"}]}`))
	if err != nil || len(items) != 1 {
		t.Fatalf("array: %v %v", items, err)
	}
}

func TestBuildShoppingList(t *testing.T) {
	a, _ := cocktail.ParseDrink(json.RawMessage(`{"idDrink":"1","strDrink":"Margarita","strIngredient1":"Tequila","strMeasure1":"1 1/2 oz","strIngredient2":"Lime juice","strMeasure2":"1 oz","strIngredient3":"Salt","strMeasure3":"Pinch"}`))
	b, _ := cocktail.ParseDrink(json.RawMessage(`{"idDrink":"2","strDrink":"Tequila Shot","strIngredient1":"Tequila","strMeasure1":"1 oz","strIngredient2":"Lime juice","strMeasure2":"2 cl"}`))
	items, inBar := buildShoppingList([]cocktail.Drink{a, b}, 2, cocktail.NormSet([]string{"salt"}))
	if len(inBar) != 1 || inBar[0] != "Salt" {
		t.Fatalf("inBar: %v", inBar)
	}
	if len(items) != 2 {
		t.Fatalf("items: %+v", items)
	}
	if items[0].Ingredient != "Tequila" || items[0].Quantity != "5 oz" {
		t.Fatalf("tequila: %+v", items[0])
	}
	if items[1].Quantity != "2 oz" || len(items[1].Unparsed) != 1 || !strings.Contains(items[1].Unparsed[0], "4 cl") {
		t.Fatalf("lime: %+v", items[1])
	}
}

func TestBuildRecipeScales(t *testing.T) {
	d, _ := cocktail.ParseDrink(json.RawMessage(`{"idDrink":"1","strDrink":"Margarita","strInstructions":"Shake.","strIngredient1":"Tequila","strMeasure1":"1 1/2 oz","strIngredient2":"Salt","strMeasure2":"Rim"}`))
	one := buildRecipe(d, 1, "")
	four := buildRecipe(d, 4, "fr")
	if one.Ingredients[0].Measure == nil || four.Ingredients[0].Measure == nil || *one.Ingredients[0].Measure == *four.Ingredients[0].Measure || *four.Ingredients[0].Measure != "6 oz" {
		t.Fatalf("scaling did not run: %+v vs %+v", one.Ingredients[0], four.Ingredients[0])
	}
	if four.Language != "en" || !strings.Contains(four.Note, "no fr instructions") {
		t.Fatalf("lang fallback: %+v", four)
	}
}

func TestEmptyResultNote(t *testing.T) {
	if got := emptyResultNote(6, "fallback"); !strings.Contains(got, "catalog refresh") || !strings.Contains(got, "only 6") {
		t.Errorf("thin catalog note = %q", got)
	}
	if got := emptyResultNote(441, "fallback"); got != "fallback" {
		t.Errorf("full catalog note = %q", got)
	}
}

func TestShoppingListRangeNotCollapsed(t *testing.T) {
	d := cocktail.Drink{Name: "Mojito", Ingredients: []cocktail.Ingredient{{Name: "Light rum", Measure: "2-3 oz"}}}
	items, _ := buildShoppingList([]cocktail.Drink{d}, 6, nil)
	if len(items) != 1 || items[0].Amount != 0 || len(items[0].Unparsed) != 1 || items[0].Unparsed[0] != "12-18 oz (Mojito)" {
		t.Errorf("range item = %+v", items)
	}
}
