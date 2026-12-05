// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/themealdb/internal/store"
)

// mealMirrorLetters is every first letter TheMealDB indexes. The free API has
// no bulk list endpoint, but search.php?f=<letter> returns every full meal
// record starting with that letter, so walking a-z mirrors the whole database.
const mealMirrorLetters = "abcdefghijklmnopqrstuvwxyz"

// syncMealsMirror walks search.php?f=a..z and upserts every full meal record.
// It replaces the generic flat-list walk for the "meals" resource, whose
// generated path (filter.php with no filter) returns no rows.
func syncMealsMirror(ctx context.Context, c interface {
	Get(context.Context, string, map[string]string) (json.RawMessage, error)
}, db *store.Store, syncEvents io.Writer, started time.Time) syncResult {
	type letterResult struct {
		meals []json.RawMessage
		err   error
	}
	results := make([]letterResult, len(mealMirrorLetters))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, letter := range mealMirrorLetters {
		wg.Add(1)
		go func(i int, letter string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			raw, err := c.Get(ctx, "/search.php", map[string]string{"f": letter})
			if err != nil {
				results[i].err = fmt.Errorf("letter %s: %w", letter, err)
				return
			}
			meals, err := decodeMealsEnvelope(raw)
			if err != nil {
				results[i].err = fmt.Errorf("letter %s: %w", letter, err)
				return
			}
			results[i].meals = meals
		}(i, string(letter))
	}
	wg.Wait()

	count := 0
	var failures []error
	for _, r := range results {
		if r.err != nil {
			failures = append(failures, r.err)
		}
	}
	// A complete a-z walk is authoritative: clear old meal rows first so
	// fields or meals the API dropped do not survive via merge-on-upsert.
	// A partial walk keeps existing rows rather than deleting unseen meals.
	if len(failures) == 0 {
		if err := clearMealsMirror(ctx, db); err != nil {
			return syncResult{Resource: "meals", Err: err, Duration: time.Since(started)}
		}
	}
	for _, r := range results {
		if r.err != nil {
			continue
		}
		for _, meal := range r.meals {
			if err := db.UpsertMeals(meal); err != nil {
				return syncResult{Resource: "meals", Count: count, Err: fmt.Errorf("storing meal: %w", err), Duration: time.Since(started)}
			}
			count++
		}
	}
	if len(failures) == len(mealMirrorLetters) {
		return syncResult{Resource: "meals", Err: failures[0], Duration: time.Since(started)}
	}
	if err := db.SaveSyncState("meals", "", count); err != nil {
		return syncResult{Resource: "meals", Count: count, Err: err, Duration: time.Since(started)}
	}
	if !humanFriendly && syncEvents != nil {
		fmt.Fprintf(syncEvents, `{"event":"sync_complete","resource":"meals","total":%d,"duration_ms":%d}`+"\n", count, time.Since(started).Milliseconds())
	}
	res := syncResult{Resource: "meals", Count: count, Duration: time.Since(started)}
	if len(failures) > 0 {
		res.Warn = fmt.Errorf("meals mirror incomplete: %d of %d letters failed (first: %v)", len(failures), len(mealMirrorLetters), failures[0])
	}
	return res
}

// decodeMealsEnvelope extracts the meals array from TheMealDB's
// {"meals": [...]} envelope. A null or non-array value (no matches, or a
// premium-only message) yields no rows.
func decodeMealsEnvelope(raw json.RawMessage) ([]json.RawMessage, error) {
	var env struct {
		Meals json.RawMessage `json:"meals"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("decoding meals envelope: %w", err)
	}
	var meals []json.RawMessage
	if len(env.Meals) == 0 || env.Meals[0] != '[' {
		return nil, nil
	}
	if err := json.Unmarshal(env.Meals, &meals); err != nil {
		return nil, fmt.Errorf("decoding meals: %w", err)
	}
	return meals, nil
}

// clearMealsMirror deletes the mirrored meal rows (typed table and generic
// resources rows) ahead of an authoritative full refresh.
func clearMealsMirror(ctx context.Context, db *store.Store) error {
	if _, err := db.DB().ExecContext(ctx, `DELETE FROM meals`); err != nil {
		return fmt.Errorf("clearing meals mirror: %w", err)
	}
	if _, err := db.DB().ExecContext(ctx, `DELETE FROM resources WHERE resource_type = 'meals'`); err != nil {
		return fmt.Errorf("clearing meals mirror: %w", err)
	}
	return nil
}
