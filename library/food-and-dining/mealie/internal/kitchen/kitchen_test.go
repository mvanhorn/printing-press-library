package kitchen

import (
	"reflect"
	"testing"
	"time"
)

var (
	orange     = &Food{Name: "orange", PluralName: "oranges"}
	salmon     = &Food{Name: "salmon"}
	ounce      = &Unit{Name: "ounce", PluralName: "ounces"}
	tablespoon = &Unit{Name: "tablespoon", PluralName: "tablespoons", Abbreviation: "tbsp", UseAbbreviation: true}
)

func TestServingsOf(t *testing.T) {
	cases := map[string]struct {
		recipe RecipeSummary
		want   float64
	}{
		"servings":       {RecipeSummary{RecipeServings: 4, RecipeYieldQuantity: 12}, 4},
		"yield fallback": {RecipeSummary{RecipeYieldQuantity: 12}, 12},
		"unknown":        {RecipeSummary{}, 0},
	}
	for name, tc := range cases {
		if got := ServingsOf(tc.recipe); got != tc.want {
			t.Errorf("%s: ServingsOf = %v, want %v", name, got, tc.want)
		}
	}
}

func TestFormatQuantity(t *testing.T) {
	cases := map[float64]string{1: "1", 1.5: "1.5", 2.0 / 3: "0.67", 36: "36"}
	for input, want := range cases {
		if got := FormatQuantity(input); got != want {
			t.Errorf("FormatQuantity(%v) = %q, want %q", input, got, want)
		}
	}
}

func TestLineTextUnitAndFoodLabels(t *testing.T) {
	if got := LineText(Ingredient{OriginalText: "a pinch", Note: "note"}); got != "a pinch" {
		t.Errorf("LineText = %q", got)
	}
	if got := LineText(Ingredient{ReferencedRecipe: &RecipeRef{Name: "Stock"}}); got != "Stock" {
		t.Errorf("LineText referenced = %q", got)
	}
	if got := UnitLabel(tablespoon, 3); got != "tbsp" {
		t.Errorf("UnitLabel abbreviation = %q", got)
	}
	if got := UnitLabel(ounce, 2); got != "ounces" {
		t.Errorf("UnitLabel plural = %q", got)
	}
	if got := FoodLabel(orange, nil, 2); got != "oranges" {
		t.Errorf("FoodLabel plural = %q", got)
	}
	if got := FoodLabel(nil, nil, 2); got != "" {
		t.Errorf("FoodLabel nil = %q", got)
	}
}

func TestScaleIngredients(t *testing.T) {
	items := []Ingredient{
		{Quantity: 2, Food: orange, Note: "sliced", Display: "2 oranges sliced"},
		{Quantity: 30, Unit: ounce, Food: salmon, Display: "30 ounces salmon"},
		{Note: "salt to taste", Display: "salt to taste"},
	}
	got := ScaleIngredients(items, 2)
	want := []string{"4 oranges sliced", "60 ounces salmon", "salt to taste"}
	for index, line := range got {
		if line.Display != want[index] {
			t.Errorf("line %d = %q, want %q", index, line.Display, want[index])
		}
	}
	if got[2].Scaled {
		t.Error("a line without a quantity must not be marked scaled")
	}
	if unchanged := ScaleIngredients(items, 1); unchanged[0].Display != "2 oranges sliced" {
		t.Errorf("factor 1 changed the line: %q", unchanged[0].Display)
	}
}

func TestScaleKeepsNameKnownOnlyFromText(t *testing.T) {
	got := ScaleIngredients([]Ingredient{{Quantity: 2, Display: "2 eggs", OriginalText: "2 eggs"}}, 2)
	if len(got) != 1 || got[0].Display != "2 eggs" || got[0].Scaled || got[0].Quantity != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestScaleUnlinkedLines(t *testing.T) {
	cup := &Unit{Name: "cup", PluralName: "cups"}
	cases := []struct {
		item   Ingredient
		want   string
		scaled bool
	}{
		{Ingredient{Quantity: 2, Note: "large", OriginalText: "2 large eggs", Display: "2 large"}, "2 large", false},
		{Ingredient{Quantity: 2, Note: "beaten", Display: "2 eggs, beaten"}, "2 eggs, beaten", false},
		{Ingredient{Quantity: 1.5, Unit: cup, Note: "flour, sifted", Display: "1 ½ cups flour, sifted"}, "3 cups flour, sifted", true},
		{Ingredient{Quantity: 2, Note: "eggs", Display: "2 eggs"}, "4 eggs", true},
	}
	for _, tc := range cases {
		got := ScaleIngredients([]Ingredient{tc.item}, 2)
		if len(got) != 1 || got[0].Display != tc.want || got[0].Scaled != tc.scaled {
			t.Errorf("%+v: got %+v", tc.item, got)
		}
	}
}

func TestFind(t *testing.T) {
	candidates := []Candidate{
		{ID: "1", Slug: "tomato", Name: "Tomato"},
		{ID: "2", Name: "Tomato paste"},
		{ID: "3", Name: "Aubergine", Alternates: []string{"eggplant"}},
	}
	cases := map[string][]int{
		"tomato":   {0},
		"2":        {1},
		"eggplant": {2},
		"tom":      {0, 1},
		"basil":    nil,
		"  ":       nil,
	}
	for query, want := range cases {
		if got := Find(query, candidates); !reflect.DeepEqual(got, want) {
			t.Errorf("Find(%q) = %v, want %v", query, got, want)
		}
	}
}

func TestCandidateBuilders(t *testing.T) {
	food := FoodCandidate(Food{ID: "f", Name: "egg", PluralName: "eggs", Aliases: []Alias{{Name: "huevo"}}})
	if !reflect.DeepEqual(food.Alternates, []string{"eggs", "huevo"}) {
		t.Errorf("food alternates = %v", food.Alternates)
	}
	if got := OrganizerCandidate(Organizer{Slug: "quick"}).Slug; got != "quick" {
		t.Errorf("organizer slug = %q", got)
	}
	if got := RecipeCandidate(RecipeSummary{Name: "Soup"}).Name; got != "Soup" {
		t.Errorf("recipe name = %q", got)
	}
	cases := map[string]struct {
		item ShoppingItem
		want string
	}{
		"food":    {ShoppingItem{Food: salmon, Display: "30 ounces salmon"}, "salmon"},
		"note":    {ShoppingItem{Note: "paper towels"}, "paper towels"},
		"display": {ShoppingItem{Display: "milk"}, "milk"},
	}
	for name, tc := range cases {
		if got := ShoppingItemCandidate(tc.item).Name; got != tc.want {
			t.Errorf("%s: name = %q, want %q", name, got, tc.want)
		}
	}
}

func TestWeek(t *testing.T) {
	start := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	entries := []PlanEntry{
		{ID: 1, Date: "2026-03-04", EntryType: "dinner", Recipe: &RecipeSummary{Name: "Soup", Slug: "soup"}},
		{ID: 2, Date: "2026-04-01", EntryType: "dinner", Title: "outside"},
	}
	week := Week(start, 3, entries)
	if len(week) != 3 || week[0].Weekday != "Monday" || len(week[0].Entries) != 0 {
		t.Fatalf("unexpected week: %+v", week)
	}
	if len(week[2].Entries) != 1 || week[2].Entries[0].Slug != "soup" {
		t.Fatalf("unexpected wednesday: %+v", week[2])
	}
	if got := EntryName(entries[1]); got != "outside" {
		t.Errorf("EntryName = %q", got)
	}
}

func TestWeekLongEntriesCoverEveryDay(t *testing.T) {
	entry := PlanEntry{ID: 7, Date: "2026-03-02", EndDate: "2026-03-08", Title: "Leftovers"}
	for day, want := range map[string]bool{"2026-03-01": false, "2026-03-02": true, "2026-03-05": true, "2026-03-08": true, "2026-03-09": false} {
		if got := Covers(entry, day); got != want {
			t.Errorf("Covers(%s) = %v", day, got)
		}
	}
	week := Week(time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC), 2, []PlanEntry{entry})
	if len(week[0].Entries) != 1 || len(week[1].Entries) != 1 || week[0].Entries[0].Until != "2026-03-08" {
		t.Errorf("week-long entry missing: %+v", week)
	}
}

func TestMergeIngredientsCountsRepeatedText(t *testing.T) {
	eggs := []Ingredient{{Note: "2 eggs"}}
	got := MergeIngredients([]RecipePortion{{Recipe: "A", Factor: 2, Items: eggs}, {Recipe: "B", Factor: 1, Items: eggs}})
	if len(got) != 1 || got[0].Display != "2 eggs (x3)" {
		t.Errorf("got %+v", got)
	}
}

func TestMergeIngredients(t *testing.T) {
	portions := []RecipePortion{
		{Recipe: "A", Factor: 1, Items: []Ingredient{{Quantity: 1, Food: orange}, {Note: "salt", Display: "salt"}}},
		{Recipe: "B", Factor: 2, Items: []Ingredient{{Quantity: 2, Food: orange}, {Quantity: 3, Unit: ounce, Food: salmon}}},
	}
	got := MergeIngredients(portions)
	want := []string{"5 oranges", "6 ounces salmon", "salt"}
	if len(got) != len(want) {
		t.Fatalf("got %d lines: %+v", len(got), got)
	}
	for index, line := range got {
		if line.Display != want[index] {
			t.Errorf("line %d = %q, want %q", index, line.Display, want[index])
		}
	}
	if !reflect.DeepEqual(got[0].Recipes, []string{"A", "B"}) {
		t.Errorf("recipes = %v", got[0].Recipes)
	}
	if len(MergeIngredients(nil)) != 0 {
		t.Error("no portions must give no lines")
	}
}

func TestNormalizeNameAndURL(t *testing.T) {
	names := map[string]string{"कि": "कि", "Tomatoes": "tomato", "Cherry-tomato": "cherry tomato", "Berries": "berry", "Couscous": "couscous", "Swiss": "swiss"}
	for input, want := range names {
		if got := NormalizeName(input); got != want {
			t.Errorf("NormalizeName(%q) = %q, want %q", input, got, want)
		}
	}
	left := NormalizeURL("https://www.Example.com/soup/?utm_source=x#top")
	right := NormalizeURL("http://example.com/soup")
	if left != right || left != "example.com/soup" {
		t.Errorf("NormalizeURL mismatch: %q vs %q", left, right)
	}
	if got := NormalizeURL("not a url"); got != "" {
		t.Errorf("NormalizeURL(invalid) = %q", got)
	}
}

func TestDuplicates(t *testing.T) {
	groups := Duplicates([]Record{
		{ID: "1", Name: "Tomato", Keys: []string{"tomato"}, Uses: 1},
		{ID: "2", Name: "Tomatoes", Keys: []string{"tomato"}, Uses: 5},
		{ID: "3", Name: "Basil", Keys: []string{"basil", "basil"}},
		{ID: "4", Name: "Pomodoro", Keys: []string{"pomodoro", "tomato"}},
	})
	if len(groups) != 1 || len(groups[0].Members) != 3 {
		t.Fatalf("unexpected groups: %+v", groups)
	}
	if groups[0].Members[0].ID != "2" || groups[0].Key != "tomato" {
		t.Errorf("most used member must come first: %+v", groups[0])
	}
}

func TestUnparsedLines(t *testing.T) {
	got := UnparsedLines([]Ingredient{
		{Food: orange},
		{ReferencedRecipe: &RecipeRef{Name: "Stock"}},
		{Note: "2 cups flour"},
		{OriginalText: "a pinch of salt"},
		{Title: "Sauce"},
	})
	if !reflect.DeepEqual(got, []string{"2 cups flour", "a pinch of salt"}) {
		t.Errorf("UnparsedLines = %v", got)
	}
}

func TestRediscover(t *testing.T) {
	recipes := []RecipeSummary{
		{ID: "a", Name: "A", Rating: 3, DateAdded: "2026-01-02"},
		{ID: "b", Name: "B", Rating: 5},
		{ID: "c", Name: "C", Rating: 3, DateAdded: "2026-01-01"},
		{ID: "d", Name: "D", Rating: 1},
	}
	got := Rediscover(recipes, map[string]bool{"b": true}, 2, 2)
	if len(got) != 2 || got[0].ID != "c" || got[1].ID != "a" {
		t.Errorf("Rediscover = %+v", got)
	}
}

func TestMissing(t *testing.T) {
	if got := Missing(RecipeSummary{}); !reflect.DeepEqual(got, []string{"tag", "category", "image"}) {
		t.Errorf("Missing = %v", got)
	}
	full := RecipeSummary{Image: "x", Tags: []Organizer{{}}, Categories: []Organizer{{}}}
	if got := Missing(full); len(got) != 0 {
		t.Errorf("Missing(full) = %v", got)
	}
}
