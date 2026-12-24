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

	stored, failures, err := refreshCatalog(ctx, flags, db, nil, false)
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
	if _, _, err := refreshCatalog(ctx, flags, db, nil, true); err != nil {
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

	failing.Store("abcdefghijklmnopqrstuvwxyz0123456789")
	if _, _, err := refreshCatalog(ctx, flags, db, nil, false); err == nil {
		t.Fatalf("expected an error when every letter fails")
	}
	if drinks, _ := readCatalog(ctx, db); len(drinks) != 1 || drinks[0].Name != "Retired Drink" {
		t.Fatalf("failed refresh changed the old catalog: %+v", drinks)
	}

	failing.Store("")
	if _, _, err := refreshCatalog(ctx, flags, db, nil, false); err != nil {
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
	if _, _, err := refreshCatalog(context.Background(), flags, db, nil, false); err == nil || !strings.Contains(err.Error(), noLocalDataEnvVar) {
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

func TestPendingRetryCompletingSweepPrunesRetired(t *testing.T) {
	failing := &atomic.Value{}
	failing.Store("b")
	srv := letterServer(t, failing)
	defer srv.Close()
	flags := testCatalogFlags(t, srv)
	db := testCatalogStore(t)
	ctx := context.Background()

	retired := json.RawMessage(`{"idDrink":"gone-1","strDrink":"Retired Drink","strIngredient1":"Rum"}`)
	if _, _, err := db.UpsertBatch(catalogResource, []json.RawMessage{retired}); err != nil {
		t.Fatal(err)
	}

	if _, _, err := refreshCatalog(ctx, flags, db, nil, false); err != nil {
		t.Fatalf("partial sweep: %v", err)
	}
	if gen, pending, _ := db.CatalogSweepState(ctx); gen != 1 || pending != "b" {
		t.Fatalf("interrupted sweep state = gen %d pending %q, want gen 1 pending b", gen, pending)
	}
	if !hasDrink(t, db, "Retired Drink") {
		t.Fatalf("partial sweep must not prune")
	}

	failing.Store("")
	if _, _, err := refreshCatalog(ctx, flags, db, nil, true); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if hasDrink(t, db, "Retired Drink") {
		t.Fatalf("retry that completed the sweep did not prune the retired drink")
	}
	if p, _ := db.CatalogPending(ctx); p != "" {
		t.Fatalf("pending after completion = %q", p)
	}
	if _, last, _, _ := db.GetSyncState(catalogResource); last.IsZero() {
		t.Fatalf("sync state not saved after completion")
	}
	if drinks, _ := readCatalog(ctx, db); len(drinks) != len(catalogLetters) {
		t.Fatalf("catalog holds %d drinks, want %d", len(drinks), len(catalogLetters))
	}
}

func TestLoadCatalogRetryUsesOwnBudgetAndFallsBack(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()
	flags := testCatalogFlags(t, srv)
	path := filepath.Join(t.TempDir(), "c.db")
	ctx := context.Background()
	seed, err := store.OpenWithContext(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	saved := json.RawMessage(`{"idDrink":"keep-1","strDrink":"Saved Drink","strIngredient1":"Gin"}`)
	if _, _, err := seed.UpsertBatch(catalogResource, []json.RawMessage{saved}); err != nil {
		t.Fatal(err)
	}
	if _, err := seed.CommitCatalog(ctx, catalogResource, store.CatalogCommit{Mode: store.CatalogNewSweep, Failed: "z"}); err != nil {
		t.Fatal(err)
	}
	_ = seed.Close()

	old := catalogRetryBudget
	catalogRetryBudget = 600 * time.Millisecond
	t.Cleanup(func() { catalogRetryBudget = old })

	// The command deadline (100ms) runs out during the retry; the retry must
	// keep its own budget and the stored drinks must still come back.
	cmdCtx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	cmd := newCatalogCmd(flags)
	var stderr bytes.Buffer
	cmd.SetErr(&stderr)
	cmd.SetContext(cmdCtx)

	start := time.Now()
	db, drinks, _, err := loadCatalog(cmdCtx, cmd, flags, path)
	if err != nil {
		t.Fatalf("loadCatalog: %v (stderr: %s)", err, stderr.String())
	}
	defer db.Close()
	if elapsed := time.Since(start); elapsed < 500*time.Millisecond || elapsed > 4*time.Second {
		t.Fatalf("retry did not run on its own budget: took %v", elapsed)
	}
	if cmdCtx.Err() == nil {
		t.Fatalf("test setup: command deadline should have passed")
	}
	if len(drinks) != 1 || drinks[0].Name != "Saved Drink" {
		t.Fatalf("did not fall back to stored drinks: %+v", drinks)
	}
	if !strings.Contains(stderr.String(), "using the 1 drinks already stored") {
		t.Fatalf("missing fallback warning: %s", stderr.String())
	}
	if p, _ := db.CatalogPending(context.Background()); p != "z" {
		t.Fatalf("pending letters lost after a failed retry: %q", p)
	}
}

func hasDrink(t *testing.T, db *store.Store, name string) bool {
	t.Helper()
	drinks, err := readCatalog(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range drinks {
		if d.Name == name {
			return true
		}
	}
	return false
}

// TestOverlappingRetryAndFailingRefreshKeepValidDrinks interleaves a pending
// retry with a full refresh that fails on another letter, each on its own
// store handle like two processes. The retry belongs to generation 1; the
// refresh starts generation 2 while the retry is still fetching. The retry
// must write nothing, no valid drink may be deleted, and generation 2's
// pending letter must survive until its own retry completes it.
func TestOverlappingRetryAndFailingRefreshKeepValidDrinks(t *testing.T) {
	var failing atomic.Value
	failing.Store("b")
	var blockNextB atomic.Bool
	bArrived := make(chan struct{})
	releaseB := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l := r.URL.Query().Get("f")
		if l == "b" && blockNextB.CompareAndSwap(true, false) {
			close(bArrived)
			<-releaseB
		}
		if bad, _ := failing.Load().(string); l != "" && strings.Contains(bad, l) {
			http.Error(w, `{"error":"bad letter"}`, http.StatusBadRequest)
			return
		}
		fmt.Fprintf(w, `{"drinks":[{"idDrink":"id-%s","strDrink":"Drink %s","strIngredient1":"Gin","strMeasure1":"1 oz"}]}`, l, l)
	}))
	defer srv.Close()
	flags := testCatalogFlags(t, srv)
	path := filepath.Join(t.TempDir(), "c.db")
	ctx := context.Background()
	open := func() *store.Store {
		db, err := store.OpenWithContext(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	retryDB, refreshDB := open(), open()

	retired := json.RawMessage(`{"idDrink":"gone-1","strDrink":"Retired Drink","strIngredient1":"Rum"}`)
	if _, _, err := refreshDB.UpsertBatch(catalogResource, []json.RawMessage{retired}); err != nil {
		t.Fatal(err)
	}
	// Generation 1: every letter but b.
	if _, _, err := refreshCatalog(ctx, flags, refreshDB, nil, false); err != nil {
		t.Fatalf("generation 1 sweep: %v", err)
	}

	// The retry for generation 1 starts and blocks while fetching b.
	failing.Store("")
	blockNextB.Store(true)
	retryErr := make(chan error, 1)
	go func() {
		_, _, err := refreshCatalog(ctx, flags, retryDB, nil, true)
		retryErr <- err
	}()
	select {
	case <-bArrived:
	case <-time.After(10 * time.Second):
		t.Fatal("retry never fetched b")
	}

	// Meanwhile a full refresh fails on c and starts generation 2.
	failing.Store("c")
	if _, _, err := refreshCatalog(ctx, flags, refreshDB, nil, false); err != nil {
		t.Fatalf("generation 2 sweep: %v", err)
	}
	failing.Store("")
	close(releaseB)
	if err := <-retryErr; err != nil {
		t.Fatalf("superseded retry: %v", err)
	}

	gen, pending, err := refreshDB.CatalogSweepState(ctx)
	if err != nil || gen != 2 || pending != "c" {
		t.Fatalf("after overlap: gen %d pending %q err %v, want gen 2 pending c", gen, pending, err)
	}
	drinks, _ := readCatalog(ctx, refreshDB)
	ids := map[string]bool{}
	for _, d := range drinks {
		ids[d.ID] = true
	}
	for _, l := range catalogLetters {
		if !ids["id-"+string(l)] {
			t.Fatalf("valid drink id-%c was deleted by the overlapping retry", l)
		}
	}
	if !hasDrink(t, refreshDB, "Retired Drink") {
		t.Fatalf("an unfinished generation pruned rows")
	}
	if _, last, _, _ := refreshDB.GetSyncState(catalogResource); !last.IsZero() {
		t.Fatalf("sync state saved while generation 2 still has pending letters")
	}

	// A retry for generation 2 completes it and only then prunes.
	if _, _, err := refreshCatalog(ctx, flags, retryDB, nil, true); err != nil {
		t.Fatalf("generation 2 retry: %v", err)
	}
	if _, pending, _ := retryDB.CatalogSweepState(ctx); pending != "" {
		t.Fatalf("pending after completing generation 2 = %q", pending)
	}
	if hasDrink(t, retryDB, "Retired Drink") {
		t.Fatalf("completed generation did not prune the retired drink")
	}
	if drinks, _ := readCatalog(ctx, retryDB); len(drinks) != len(catalogLetters) {
		t.Fatalf("catalog holds %d drinks, want %d", len(drinks), len(catalogLetters))
	}
}
