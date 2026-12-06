// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/themealdb/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/food-and-dining/themealdb/internal/store"
)

func fixtureMeal(id, name, category, area string, ingredients ...string) json.RawMessage {
	return fixtureMealInCountry(id, name, category, area, "", ingredients...)
}

func fixtureMealInCountry(id, name, category, area, country string, ingredients ...string) json.RawMessage {
	obj := map[string]any{
		"idMeal": id, "strMeal": name, "strCategory": category, "strArea": area,
		"strMealThumb": "https://example.test/" + id + ".jpg", "strInstructions": "Cook it.",
	}
	if country != "" {
		obj["strCountry"] = country
	}
	if area == "" {
		obj["strArea"] = nil
	}
	for i, ing := range ingredients {
		obj["strIngredient"+string(rune('1'+i))] = ing
		obj["strMeasure"+string(rune('1'+i))] = "1 cup"
	}
	raw, _ := json.Marshal(obj)
	return raw
}

type fakeLetterClient struct{ fail map[string]bool }

func (f fakeLetterClient) Get(_ context.Context, _ string, params map[string]string) (json.RawMessage, error) {
	letter := params["f"]
	if f.fail[letter] {
		return nil, errors.New("upstream 500")
	}
	if letter == "a" {
		return json.RawMessage(`{"meals":[` + string(fixtureMeal("52772", "Apple Pie", "Dessert", "British", "Apple")) + `]}`), nil
	}
	return json.RawMessage(`{"meals":null}`), nil
}

func seedMealsMirror(t *testing.T, complete bool, meals ...json.RawMessage) {
	t.Helper()
	dbPath := defaultDBPath("themealdb-pp-cli")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := store.OpenWithContext(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ReplaceMealsMirror(context.Background(), meals, true, complete); err != nil {
		t.Fatal(err)
	}
}

func mealsMirrorStamp(t *testing.T, db *store.Store) int {
	t.Helper()
	var complete int
	if err := db.DB().QueryRow(`SELECT last_attempt_complete FROM sync_state WHERE resource_type = 'meals'`).Scan(&complete); err != nil {
		t.Fatal(err)
	}
	return complete
}

func TestSyncMealsMirrorPartialWalkStaysIncomplete(t *testing.T) {
	db, err := store.OpenWithContext(context.Background(), filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	res := syncMealsMirror(context.Background(), fakeLetterClient{fail: map[string]bool{"b": true}}, db, nil, time.Now())
	if res.Err != nil || res.Warn == nil {
		t.Fatalf("partial walk: err=%v warn=%v", res.Err, res.Warn)
	}
	if got := mealsMirrorStamp(t, db); got != 0 {
		t.Fatalf("partial walk stamped last_attempt_complete=%d, want 0", got)
	}
	res = syncMealsMirror(context.Background(), fakeLetterClient{}, db, nil, time.Now())
	if res.Err != nil || res.Warn != nil {
		t.Fatalf("full walk: err=%v warn=%v", res.Err, res.Warn)
	}
	if got := mealsMirrorStamp(t, db); got != 1 {
		t.Fatalf("full walk stamped last_attempt_complete=%d, want 1", got)
	}
}

func runMealsLocal(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := RootCmd()
	cmd.SetArgs(append(args, "--data-source", "local", "--json"))
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	err := cmd.Execute()
	return out.String(), errOut.String(), err
}

func TestLocalMealsEndpointsReadMirror(t *testing.T) {
	testenv.Isolate(t)
	seedMealsMirror(t, true,
		fixtureMeal("52772", "Teriyaki Chicken Casserole", "Chicken", "Japanese", "soy sauce", "Chicken Breast"),
		fixtureMeal("52959", "Baked salmon with fennel", "Seafood", "British", "Salmon"),
	)
	cases := []struct {
		args []string
		want string
		deny string
	}{
		{[]string{"meals", "lookup", "--id", "52772"}, "Teriyaki Chicken Casserole", "Baked salmon"},
		{[]string{"meals", "search", "--name", "salmon"}, "Baked salmon", "Teriyaki"},
		{[]string{"meals", "search", "--letter", "t"}, "Teriyaki", "Baked salmon"},
		{[]string{"meals", "filter", "--ingredient", "chicken_breast"}, "52772", "52959"},
		{[]string{"meals", "filter", "--category", "seafood"}, "52959", "52772"},
		{[]string{"meals", "filter", "--area", "Japanese"}, "52772", "52959"},
		{[]string{"meals", "random"}, "idMeal", ""},
	}
	for _, c := range cases {
		out, stderr, err := runMealsLocal(t, c.args...)
		if err != nil {
			t.Fatalf("%v: %v\nstderr: %s", c.args, err, stderr)
		}
		if !strings.Contains(out, c.want) || (c.deny != "" && strings.Contains(out, c.deny)) {
			t.Fatalf("%v: output %s, want %q without %q", c.args, out, c.want, c.deny)
		}
	}
	if out, _, err := runMealsLocal(t, "meals", "lookup", "--id", "1"); err != nil || strings.Contains(out, "idMeal") {
		t.Fatalf("missing id on complete mirror should be empty, got %s err=%v", out, err)
	}
}

func TestLocalMealsLookupMissOnPartialMirrorErrors(t *testing.T) {
	testenv.Isolate(t)
	seedMealsMirror(t, false, fixtureMeal("52772", "Teriyaki Chicken Casserole", "Chicken", "Japanese", "Chicken"))
	if _, _, err := runMealsLocal(t, "meals", "lookup", "--id", "1"); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("expected incomplete-mirror error, got %v", err)
	}
	_, stderr, err := runMealsLocal(t, "meals", "search", "--name", "chicken")
	if err != nil || !strings.Contains(stderr, "incomplete") {
		t.Fatalf("expected partial warning, err=%v stderr=%s", err, stderr)
	}
}

func TestMealSelectorsRequireExactlyOne(t *testing.T) {
	testenv.Isolate(t)
	cases := [][]string{
		{"meals", "filter", "--category", "Seafood", "--area", "British"},
		{"meals", "filter"},
		{"meals", "search", "--name", "pie", "--letter", "a"},
		{"meals", "search"},
		{"meals", "filter", "--category", "Seafood", "--ingredient", "salmon", "--dry-run"},
	}
	for _, args := range cases {
		cmd := RootCmd()
		cmd.SetArgs(args)
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "exactly one") {
			t.Fatalf("%v: want exactly-one usage error, got %v", args, err)
		}
	}
}

func TestShoppingKeepsCompoundMeasures(t *testing.T) {
	if _, _, ok := parseMeasure("1 cup plus 2 tbsp"); ok {
		t.Fatal("compound measure must not parse as summable")
	}
	if q, u, ok := parseMeasure("2 Tbsp."); !ok || q != 2 || u != "tbsp" {
		t.Fatalf("2 Tbsp. parsed as %v %q %v", q, u, ok)
	}
	if q, u, ok := parseMeasure("2 large"); !ok || q != 2 || u != "large" {
		t.Fatalf("2 large parsed as %v %q %v", q, u, ok)
	}
	one := []mealRecord{{ID: "1", Name: "A", Ingredients: []ingredientLine{{"Sugar", "1 cup plus 2 tbsp"}}}}
	items, _ := aggregateShopping(one, nil)
	if len(items) != 1 || items[0].Total != "1 cup plus 2 tbsp" {
		t.Fatalf("single compound measure must be kept verbatim, got %+v", items)
	}
	two := append(one, mealRecord{ID: "2", Name: "B", Ingredients: []ingredientLine{{"Sugar", "1 cup"}}})
	items, _ = aggregateShopping(two, nil)
	if len(items) != 1 || items[0].Total != "" {
		t.Fatalf("compound + simple measures must stay unsummed, got %+v", items)
	}
}

func TestLocalMealsFilterMatchesCountryAndKeepsSummaryFields(t *testing.T) {
	testenv.Isolate(t)
	seedMealsMirror(t, true,
		fixtureMealInCountry("53463", "Belgian Stoemp", "Side", "", "Belgium", "Potatoes"),
		fixtureMealInCountry("52772", "Teriyaki Chicken Casserole", "Chicken", "Japanese", "Japan", "Chicken"),
	)
	out, stderr, err := runMealsLocal(t, "meals", "filter", "--area", "belgium")
	if err != nil {
		t.Fatalf("filter --area belgium: %v\n%s", err, stderr)
	}
	var env struct {
		Results []map[string]any `json:"results"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("decode %s: %v", out, err)
	}
	if len(env.Results) != 1 || env.Results[0]["idMeal"] != "53463" {
		t.Fatalf("country filter results = %+v", env.Results)
	}
	row := env.Results[0]
	for _, key := range []string{"idMeal", "strMeal", "strMealThumb", "strArea", "strCountry"} {
		if _, ok := row[key]; !ok {
			t.Fatalf("summary missing %s: %+v", key, row)
		}
	}
	if row["strCountry"] != "Belgium" || row["strArea"] != nil {
		t.Fatalf("summary fields = %+v", row)
	}
	out, _, err = runMealsLocal(t, "meals", "filter", "--area", "Japanese")
	if err != nil || !strings.Contains(out, "52772") || strings.Contains(out, "53463") {
		t.Fatalf("area-name filter: %s err=%v", out, err)
	}
}
