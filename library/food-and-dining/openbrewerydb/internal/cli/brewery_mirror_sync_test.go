// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/openbrewerydb/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/food-and-dining/openbrewerydb/internal/store"
)

// fakeBreweryAPI serves /breweries with page/per_page/by_state over 150 rows:
// rows 0-119 are in state "s1", the rest in "s2".
func fakeBreweryAPI(t *testing.T) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var all []map[string]any
	for i := 0; i < 150; i++ {
		state := "s1"
		if i >= 120 {
			state = "s2"
		}
		all = append(all, map[string]any{"id": fmt.Sprintf("b%03d", i), "name": fmt.Sprintf("Brewery %03d", i), "brewery_type": "micro", "state_province": state, "country": "United States"})
	}
	// The handler runs on server goroutines, so the counter is atomic.
	var unfilteredFirstPage atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/breweries" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		if q.Get("by_state") == "" && (q.Get("page") == "" || q.Get("page") == "1") {
			unfilteredFirstPage.Add(1)
		}
		rows := all
		if s := q.Get("by_state"); s != "" {
			rows = nil
			for _, b := range all {
				if b["state_province"] == s {
					rows = append(rows, b)
				}
			}
		}
		per, _ := strconv.Atoi(q.Get("per_page"))
		if per <= 0 {
			per = 50
		}
		page, _ := strconv.Atoi(q.Get("page"))
		if page <= 0 {
			page = 1
		}
		start, end := (page-1)*per, page*per
		if start > len(rows) {
			start = len(rows)
		}
		if end > len(rows) {
			end = len(rows)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rows[start:end])
	}))
	t.Cleanup(srv.Close)
	return srv, &unfilteredFirstPage
}

func mirrorState(t *testing.T) (bool, int) {
	t.Helper()
	ctx := context.Background()
	db, err := store.OpenWithContext(ctx, defaultDBPath("openbrewerydb-pp-cli"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	n, err := db.Count(breweryResource)
	if err != nil {
		t.Fatal(err)
	}
	return mirrorComplete(ctx, db), n
}

// Exact review sequence: a capped filtered sync, then a plain sync. The
// filtered checkpoint is keyed by its params, so the plain sync must start
// from the unfiltered first page and finish as a full mirror.
func TestPlainSyncDoesNotResumeFilteredCheckpoint(t *testing.T) {
	testenv.Isolate(t)
	srv, firstPages := fakeBreweryAPI(t)
	t.Setenv("OPENBREWERYDB_BASE_URL", srv.URL)

	if _, err := runRoot(t, "sync", "--resources", "breweries", "--param", "by_state=s1", "--max-pages", "1", "--json"); err != nil {
		t.Fatalf("capped filtered sync: %v", err)
	}
	if complete, _ := mirrorState(t); complete {
		t.Fatal("capped filtered sync must not record a mirror")
	}
	firstPages.Store(0)
	if _, err := runRoot(t, "sync", "--resources", "breweries", "--json"); err != nil {
		t.Fatalf("plain sync: %v", err)
	}
	if firstPages.Load() == 0 {
		t.Fatal("plain sync resumed from the filtered checkpoint instead of fetching the unfiltered first page")
	}
	if complete, n := mirrorState(t); !complete || n != 150 {
		t.Fatalf("plain sync from page 1: complete=%v rows=%d, want true/150", complete, n)
	}
}

// A walk that resumes its own capped checkpoint never re-reads page 1 in
// this run, so it does not record coverage; a --full walk does.
func TestResumedWalkDoesNotRecordMirror(t *testing.T) {
	testenv.Isolate(t)
	srv, _ := fakeBreweryAPI(t)
	t.Setenv("OPENBREWERYDB_BASE_URL", srv.URL)

	if _, err := runRoot(t, "sync", "--resources", "breweries", "--max-pages", "1", "--json"); err != nil {
		t.Fatalf("capped sync: %v", err)
	}
	if _, err := runRoot(t, "sync", "--resources", "breweries", "--json"); err != nil {
		t.Fatalf("resumed sync: %v", err)
	}
	if complete, _ := mirrorState(t); complete {
		t.Fatal("a resumed walk must not record a mirror")
	}
	if _, err := runRoot(t, "sync", "--resources", "breweries", "--full", "--json"); err != nil {
		t.Fatalf("full sync: %v", err)
	}
	if complete, n := mirrorState(t); !complete || n != 150 {
		t.Fatalf("full sync: complete=%v rows=%d, want true/150", complete, n)
	}
}
