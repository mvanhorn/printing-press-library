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
		name string
		cmd  func(*rootFlags) *cobra.Command
		args []string
		want string
	}{
		{"makeable", newNovelMakeableCmd, nil, `"Gin Tonic Test"`},
		{"unlock", newNovelUnlockCmd, nil, `"gin"`},
		{"pick", newNovelPickCmd, []string{"--makeable"}, `"Gin Tonic Test"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			flags := testCatalogFlags(t, srv)
			flags.timeout = 100 * time.Millisecond
			flags.asJSON = true
			path := filepath.Join(t.TempDir(), "c.db")
			seedPendingCatalog(t, path)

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
			if !strings.Contains(stdout.String(), tc.want) {
				t.Fatalf("%s output missing %s: %s", tc.name, tc.want, stdout.String())
			}
		})
	}
}

// seedPendingCatalog stores one drink, a bar holding gin and tonic, and a
// pending letter so the next catalog use runs a retry.
func seedPendingCatalog(t *testing.T, path string) {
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
	if _, err := db.AddBarItems(ctx, []string{"gin", "tonic water", "lime"}); err != nil {
		t.Fatal(err)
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
