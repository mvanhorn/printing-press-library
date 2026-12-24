// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/themealdb/internal/store"
)

const localMealsSyncHint = "Run 'themealdb-pp-cli sync --resources meals' first"

// resolveLocalMealsEndpoint answers TheMealDB's query-string endpoints
// (lookup.php, search.php, filter.php, random.php) from the a-z meals mirror.
// The generic local reader cannot: it takes the ID from the last path segment
// ("lookup.php") and treats wire parameters like s and f as stored columns.
// handled is false for any other resource or path.
func resolveLocalMealsEndpoint(ctx context.Context, db *store.Store, hintWriter io.Writer, resourceType, path string, params map[string]string) (data json.RawMessage, handled bool, err error) {
	if resourceType != "meals" {
		return nil, false, nil
	}
	endpoint := strings.Trim(path, "/")
	switch endpoint {
	case "lookup.php", "search.php", "filter.php", "random.php":
	default:
		return nil, false, nil
	}
	if hintWriter == nil {
		hintWriter = os.Stderr
	}
	meals, err := loadMirroredMealObjects(ctx, db)
	if err != nil {
		return nil, true, fmt.Errorf("querying local store: %w", err)
	}
	if len(meals) == 0 {
		return nil, true, fmt.Errorf("no local meals mirror. %s", localMealsSyncHint)
	}
	complete := mealsMirrorComplete(ctx, db)
	warnPartial := func() {
		if !complete {
			fmt.Fprintf(hintWriter, "warning: the last meals sync was incomplete; local results may be missing meals. %s again.\n", strings.TrimSuffix(localMealsSyncHint, " first"))
		}
	}
	param := func(key string) string { return strings.TrimSpace(params[key]) }

	var out []map[string]any
	switch endpoint {
	case "lookup.php":
		id := param("i")
		if id == "" {
			return nil, true, usageErr(fmt.Errorf("local lookup requires a meal id"))
		}
		for _, m := range meals {
			if mealString(m, "idMeal") == id {
				out = append(out, m)
				break
			}
		}
		if len(out) == 0 && !complete {
			return nil, true, fmt.Errorf("meal %q is not in the local mirror and the last meals sync was incomplete. %s again", id, strings.TrimSuffix(localMealsSyncHint, " first"))
		}
	case "search.php":
		name, letter := strings.ToLower(param("s")), strings.ToLower(param("f"))
		for _, m := range meals {
			mealName := strings.ToLower(mealString(m, "strMeal"))
			if name != "" && !strings.Contains(mealName, name) {
				continue
			}
			if letter != "" && !strings.HasPrefix(mealName, string([]rune(letter)[0])) {
				continue
			}
			out = append(out, m)
		}
		warnPartial()
	case "filter.php":
		ingredient := localFilterTerm(param("i"))
		category, area := localFilterTerm(param("c")), localFilterTerm(param("a"))
		for _, m := range meals {
			if category != "" && localFilterTerm(mealString(m, "strCategory")) != category {
				continue
			}
			// The live API matches area against either the area name
			// ("Japanese") or the country ("Belgium").
			if area != "" && localFilterTerm(mealString(m, "strArea")) != area && localFilterTerm(mealString(m, "strCountry")) != area {
				continue
			}
			if ingredient != "" && !mealObjectHasIngredient(m, ingredient) {
				continue
			}
			// filter.php returns MealSummary rows; keep every field it has.
			out = append(out, map[string]any{
				"strMeal":      m["strMeal"],
				"strMealThumb": m["strMealThumb"],
				"idMeal":       m["idMeal"],
				"strArea":      m["strArea"],
				"strCountry":   m["strCountry"],
			})
		}
		warnPartial()
	case "random.php":
		out = append(out, meals[rand.Intn(len(meals))])
	}
	if len(out) == 0 {
		return json.RawMessage("[]"), true, nil
	}
	data, err = json.Marshal(out)
	if err != nil {
		return nil, true, fmt.Errorf("marshaling local data: %w", err)
	}
	return data, true, nil
}

// loadMirroredMealObjects returns every full meal record in the mirror,
// deduplicated and ordered by numeric ID. Summary rows saved from filter.php
// responses carry no ingredients or instructions and are skipped.
func loadMirroredMealObjects(ctx context.Context, db *store.Store) ([]map[string]any, error) {
	rows, err := db.DB().QueryContext(ctx, `SELECT data FROM meals`)
	if err != nil {
		if syncHintMissingTable(err) {
			return nil, nil
		}
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	var meals []map[string]any
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var obj map[string]any
		if json.Unmarshal([]byte(raw), &obj) != nil {
			continue
		}
		id := mealString(obj, "idMeal")
		if !isNumericID(id) || seen[id] {
			continue
		}
		if mealString(obj, "strInstructions") == "" && mealString(obj, "strIngredient1") == "" {
			continue
		}
		seen[id] = true
		meals = append(meals, obj)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(meals, func(i, j int) bool {
		a, _ := strconv.Atoi(mealString(meals[i], "idMeal"))
		b, _ := strconv.Atoi(mealString(meals[j], "idMeal"))
		return a < b
	})
	return meals, nil
}

// mealsMirrorComplete reports whether the last meals sync walked every letter.
func mealsMirrorComplete(ctx context.Context, db *store.Store) bool {
	var complete int
	err := db.DB().QueryRowContext(ctx, `SELECT last_attempt_complete FROM sync_state WHERE resource_type = 'meals'`).Scan(&complete)
	return err == nil && complete == 1
}

// localFilterTerm normalizes a filter.php value the way the API matches it:
// case-insensitive, with underscores standing in for spaces.
func localFilterTerm(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.ReplaceAll(s, "_", " "))), " ")
}

func mealObjectHasIngredient(m map[string]any, term string) bool {
	for i := 1; i <= 20; i++ {
		if localFilterTerm(mealString(m, "strIngredient"+strconv.Itoa(i))) == term {
			return true
		}
	}
	return false
}
