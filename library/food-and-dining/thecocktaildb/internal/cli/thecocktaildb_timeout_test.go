// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/thecocktaildb/internal/store"
	"github.com/spf13/cobra"
)

// TestBarCommandsSurviveRetryPastTimeout runs makeable, unlock, and
// pick --makeable end to end while a pending-letter retry outlasts --timeout.
// Each command must fall back to the saved catalog and still read the bar,
// instead of failing the bar read on the expired command context.
func TestBarCommandsSurviveRetryPastTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()

	old := catalogRetryBudget
	catalogRetryBudget = 400 * time.Millisecond
	t.Cleanup(func() { catalogRetryBudget = old })

	cases := []struct {
		name  string
		cmd   func(*rootFlags) *cobra.Command
		args  []string
		bar   []string
		check func(t *testing.T, stdout []byte)
	}{
		{
			name: "makeable",
			cmd:  newNovelMakeableCmd,
			bar:  []string{"gin", "tonic water", "lime"},
			check: func(t *testing.T, stdout []byte) {
				var v makeableView
				if err := json.Unmarshal(stdout, &v); err != nil {
					t.Fatalf("decode makeable output: %v\n%s", err, stdout)
				}
				if len(v.Bar) != 3 {
					t.Fatalf("makeable bar = %v, want 3 seeded items", v.Bar)
				}
				if len(v.Matches) != 1 || v.Matches[0].Drink.Name != "Gin Tonic Test" || len(v.Matches[0].Missing) != 0 {
					t.Fatalf("makeable matches = %+v, want Gin Tonic Test with 0 missing", v.Matches)
				}
			},
		},
		{
			name: "unlock",
			cmd:  newNovelUnlockCmd,
			bar:  []string{"tonic water", "lime"},
			check: func(t *testing.T, stdout []byte) {
				var v unlockView
				if err := json.Unmarshal(stdout, &v); err != nil {
					t.Fatalf("decode unlock output: %v\n%s", err, stdout)
				}
				if len(v.Bar) != 2 {
					t.Fatalf("unlock bar = %v, want 2 seeded items (missing gin)", v.Bar)
				}
				if len(v.Ranking) != 1 || v.Ranking[0].Ingredient != "Gin" || v.Ranking[0].Unlocks != 1 ||
					len(v.Ranking[0].Drinks) != 1 || v.Ranking[0].Drinks[0] != "Gin Tonic Test" {
					t.Fatalf("unlock ranking = %+v, want Gin unlocking Gin Tonic Test", v.Ranking)
				}
			},
		},
		{
			name: "pick",
			cmd:  newNovelPickCmd,
			args: []string{"--makeable"},
			bar:  []string{"gin", "tonic water", "lime"},
			check: func(t *testing.T, stdout []byte) {
				var v pickView
				if err := json.Unmarshal(stdout, &v); err != nil {
					t.Fatalf("decode pick output: %v\n%s", err, stdout)
				}
				if v.Candidates != 1 || v.Drink == nil || v.Drink.Name != "Gin Tonic Test" {
					t.Fatalf("pick view = %+v, want 1 candidate Gin Tonic Test", v)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			flags := testCatalogFlags(t, srv)
			flags.timeout = 100 * time.Millisecond
			flags.asJSON = true
			path := filepath.Join(t.TempDir(), "c.db")
			seedPendingCatalog(t, path, tc.bar)

			cmd := tc.cmd(flags)
			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)
			cmd.SetContext(context.Background())
			cmd.SetArgs(append([]string{"--db", path}, tc.args...))
			if err := cmd.Execute(); err != nil {
				t.Fatalf("%s failed after retry fallback: %v (stderr: %s)", tc.name, err, stderr.String())
			}
			if !strings.Contains(stderr.String(), "using the 1 drinks already stored") {
				t.Fatalf("expected saved-data fallback warning, stderr: %s", stderr.String())
			}
			tc.check(t, stdout.Bytes())
		})
	}
}

// seedPendingCatalog stores one drink (Gin, Tonic Water, Lime), the supplied
// bar items, and a pending letter so the next catalog use runs a retry.
func seedPendingCatalog(t *testing.T, path string, bar []string) {
	t.Helper()
	ctx := context.Background()
	db, err := store.OpenWithContext(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	drink := json.RawMessage(`{"idDrink":"gt-1","strDrink":"Gin Tonic Test","strCategory":"Cocktail","strIngredient1":"Gin","strIngredient2":"Tonic Water","strIngredient3":"Lime"}`)
	if _, err := db.CommitCatalog(ctx, catalogResource, store.CatalogCommit{Mode: store.CatalogNewSweep, Items: []json.RawMessage{drink}, Done: "g", Failed: "z"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddBarItems(ctx, bar); err != nil {
		t.Fatal(err)
	}
}

// TestShoppingListReadsBarBeforeLiveFetch checks that shopping-list --subtract-bar
// loads the bar inventory before running live drink lookups.
func TestShoppingListReadsBarBeforeLiveFetch(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "c.db")
	db, err := store.OpenWithContext(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddBarItems(ctx, []string{"gin"}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Clear the bar during the live HTTP call: if shopping-list read the bar
		// beforehand, Gin stays subtracted; if it waited until after, Gin would reappear.
		hdb, err := store.OpenWithContext(ctx, path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = hdb.RemoveBarItems(ctx, []string{"gin"})
		_ = hdb.Close()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"drinks":[{"idDrink":"gt-1","strDrink":"Gin Tonic Test","strIngredient1":"Gin","strMeasure1":"2 oz","strIngredient2":"Tonic Water","strMeasure2":"4 oz","strIngredient3":"Lime","strMeasure3":"1 wedge"}]}`))
	}))
	defer srv.Close()

	flags := testCatalogFlags(t, srv)
	flags.asJSON = true
	cmd := newNovelShoppingListCmd(flags)
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetContext(ctx)
	cmd.SetArgs([]string{"--subtract-bar", "--db", path, "Gin Tonic Test"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("shopping-list failed: %v (stderr: %s)", err, stderr.String())
	}
	var v shoppingView
	if err := json.Unmarshal(stdout.Bytes(), &v); err != nil {
		t.Fatalf("decode shopping-list output: %v\n%s", err, stdout.String())
	}
	if len(v.AlreadyInBar) != 1 || v.AlreadyInBar[0] != "Gin" {
		t.Fatalf("already_in_bar = %v, want [Gin] (bar must be read before live fetch)", v.AlreadyInBar)
	}
	if len(v.Items) != 2 {
		t.Fatalf("items = %+v, want 2 items (Tonic Water and Lime)", v.Items)
	}
}

// TestCatalogRefreshDropsClearedFields checks that a full catalog record
// replaces the stored row: an ingredient or measure the API cleared must not
// survive the refresh.
func TestCatalogRefreshDropsClearedFields(t *testing.T) {
	db := testCatalogStore(t)
	ctx := context.Background()
	first := json.RawMessage(`{"idDrink":"d-1","strDrink":"Changing Drink","strIngredient1":"Gin","strMeasure1":"2 oz","strIngredient2":"Campari","strMeasure2":"1 oz"}`)
	second := json.RawMessage(`{"idDrink":"d-1","strDrink":"Changing Drink","strIngredient1":"Gin","strMeasure1":"2 oz","strIngredient2":null,"strMeasure2":""}`)
	for _, item := range []json.RawMessage{first, second} {
		if _, err := db.CommitCatalog(ctx, catalogResource, store.CatalogCommit{Mode: store.CatalogNewSweep, Items: []json.RawMessage{item}, Done: catalogLetters}); err != nil {
			t.Fatal(err)
		}
	}
	drinks, err := readCatalog(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if len(drinks) != 1 {
		t.Fatalf("catalog holds %d drinks, want 1", len(drinks))
	}
	if n := len(drinks[0].Ingredients); n != 1 {
		t.Fatalf("cleared ingredient survived refresh: %+v", drinks[0].Ingredients)
	}
	raw, err := db.ListResourceData(ctx, catalogResource)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 1 || strings.Contains(string(raw[0]), "Campari") || strings.Contains(string(raw[0]), "1 oz") {
		t.Fatalf("stored row kept cleared fields: %s", raw)
	}
}
