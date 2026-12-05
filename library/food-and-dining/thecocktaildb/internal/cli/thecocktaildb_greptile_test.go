// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/thecocktaildb/internal/client"
	"github.com/mvanhorn/printing-press-library/library/food-and-dining/thecocktaildb/internal/store"
)

// letterServer answers search.php?f=<letter> with one drink per letter and
// fails the letters in failing with HTTP 400.
func letterServer(t *testing.T, failing *atomic.Value) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l := r.URL.Query().Get("f")
		if bad, _ := failing.Load().(string); l != "" && strings.Contains(bad, l) {
			http.Error(w, `{"error":"bad letter"}`, http.StatusBadRequest)
			return
		}
		fmt.Fprintf(w, `{"drinks":[{"idDrink":"id-%s","strDrink":"Drink %s","strIngredient1":"Gin","strMeasure1":"1 oz"}]}`, l, l)
	}))
}

func testCatalogStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.OpenWithContext(context.Background(), filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func testCatalogFlags(t *testing.T, srv *httptest.Server) *rootFlags {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("THECOCKTAILDB_BASE_URL", srv.URL)
	t.Setenv(noLocalDataEnvVar, "")
	return &rootFlags{timeout: 20 * time.Second, rateLimit: client.RateLimitAuto}
}

func TestRefreshCatalogPartialFailureKeepsPendingAndRetries(t *testing.T) {
	failing := &atomic.Value{}
	failing.Store("b")
	srv := letterServer(t, failing)
	defer srv.Close()
	flags := testCatalogFlags(t, srv)
	db := testCatalogStore(t)
	ctx := context.Background()

	stored, failures, err := refreshCatalog(ctx, flags, db, nil, "")
	if err != nil || stored != len(catalogLetters)-1 || len(failures) != 1 {
		t.Fatalf("partial refresh: stored=%d failures=%v err=%v", stored, failures, err)
	}
	if p, _ := db.CatalogPending(ctx); p != "b" {
		t.Fatalf("pending = %q, want b", p)
	}
	if _, last, _, _ := db.GetSyncState(catalogResource); !last.IsZero() {
		t.Fatalf("sync state saved after a partial sweep")
	}

	failing.Store("")
	if _, _, err := refreshCatalog(ctx, flags, db, nil, "b"); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if p, _ := db.CatalogPending(ctx); p != "" {
		t.Fatalf("pending after retry = %q", p)
	}
	if _, last, _, _ := db.GetSyncState(catalogResource); last.IsZero() {
		t.Fatalf("sync state not saved after the retry completed the catalog")
	}
	drinks, _ := readCatalog(ctx, db)
	if len(drinks) != len(catalogLetters) {
		t.Fatalf("catalog holds %d drinks, want %d", len(drinks), len(catalogLetters))
	}
}

func TestRefreshCatalogFailureKeepsOldRowsAndSuccessPrunes(t *testing.T) {
	failing := &atomic.Value{}
	failing.Store("")
	srv := letterServer(t, failing)
	defer srv.Close()
	flags := testCatalogFlags(t, srv)
	db := testCatalogStore(t)
	ctx := context.Background()

	old := json.RawMessage(`{"idDrink":"gone-1","strDrink":"Retired Drink","strIngredient1":"Rum"}`)
	if _, _, err := db.UpsertBatch(catalogResource, []json.RawMessage{old}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB().Exec(`UPDATE resources SET updated_at = '2000-01-01T00:00:00Z' WHERE resource_type = ?`, catalogResource); err != nil {
		t.Fatal(err)
	}

	failing.Store("abcdefghijklmnopqrstuvwxyz0123456789")
	if _, _, err := refreshCatalog(ctx, flags, db, nil, ""); err == nil {
		t.Fatalf("expected an error when every letter fails")
	}
	if drinks, _ := readCatalog(ctx, db); len(drinks) != 1 || drinks[0].Name != "Retired Drink" {
		t.Fatalf("failed refresh changed the old catalog: %+v", drinks)
	}

	failing.Store("")
	if _, _, err := refreshCatalog(ctx, flags, db, nil, ""); err != nil {
		t.Fatalf("full refresh: %v", err)
	}
	drinks, _ := readCatalog(ctx, db)
	for _, d := range drinks {
		if d.Name == "Retired Drink" {
			t.Fatalf("complete sweep did not prune a drink the API no longer returns")
		}
	}
	if len(drinks) != len(catalogLetters) {
		t.Fatalf("catalog holds %d drinks, want %d", len(drinks), len(catalogLetters))
	}
}

func TestRefreshCatalogHonorsNoLocalData(t *testing.T) {
	failing := &atomic.Value{}
	failing.Store("")
	srv := letterServer(t, failing)
	defer srv.Close()
	flags := testCatalogFlags(t, srv)
	t.Setenv(noLocalDataEnvVar, "1")
	db := testCatalogStore(t)
	if _, _, err := refreshCatalog(context.Background(), flags, db, nil, ""); err == nil || !strings.Contains(err.Error(), noLocalDataEnvVar) {
		t.Fatalf("refresh with local data disabled: err=%v", err)
	}
	rows, _ := db.ListResourceData(context.Background(), catalogResource)
	if len(rows) != 0 {
		t.Fatalf("refresh stored %d rows with local data disabled", len(rows))
	}
}

func TestDrinksRandomBypassesResponseCache(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		fmt.Fprintf(w, `{"drinks":[{"idDrink":"%d","strDrink":"Random %d"}]}`, n, n)
	}))
	defer srv.Close()
	flags := testCatalogFlags(t, srv)
	flags.asJSON = true
	for i := 0; i < 2; i++ {
		cmd := newDrinksRandomCmd(flags)
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		cmd.SetArgs([]string{})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("drinks random: %v (%s)", err, out.String())
		}
	}
	if hits.Load() != 2 {
		t.Fatalf("random endpoint hit %d times, want 2 (cache must be bypassed)", hits.Load())
	}
}

func TestRecipeAgentOutputKeepsMeasures(t *testing.T) {
	v := recipeView{ID: "1", Name: "Test", Servings: 1, Ingredients: []recipeLine{
		{Ingredient: "Gin", Measure: strPtr("2 oz"), Scaled: true},
		{Ingredient: "Ice", Scaled: true},
		{Ingredient: "Lime", Scaled: true},
		{Ingredient: "Tonic", Measure: strPtr("4 oz"), Scaled: true},
	}}
	var out bytes.Buffer
	flags := &rootFlags{asJSON: true, compact: true, agent: true}
	if err := printJSONFilteredKeep(&out, v, flags, "measure"); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if !strings.Contains(s, `"2 oz"`) || !strings.Contains(s, `"4 oz"`) {
		t.Fatalf("agent output dropped measures: %s", s)
	}
	raw, _ := json.Marshal(v.Ingredients[1])
	if !strings.Contains(string(raw), `"measure":null`) {
		t.Fatalf("absent measure must marshal as null: %s", raw)
	}
}

func strPtr(s string) *string { return &s }
