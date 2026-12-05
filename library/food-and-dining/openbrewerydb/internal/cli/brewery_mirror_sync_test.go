// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/openbrewerydb/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/food-and-dining/openbrewerydb/internal/store"
)

// fakeBreweryAPI serves /breweries with page/per_page/by_state over 150 rows:
// rows 0-119 are in state "s1", the rest in "s2".
func fakeBreweryAPI(t *testing.T) *httptest.Server {
	t.Helper()
	var all []map[string]any
	for i := 0; i < 150; i++ {
		state := "s1"
		if i >= 120 {
			state = "s2"
		}
		all = append(all, map[string]any{"id": fmt.Sprintf("b%03d", i), "name": fmt.Sprintf("Brewery %03d", i), "brewery_type": "micro", "state_province": state, "country": "United States"})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/breweries" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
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
	return srv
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

// A capped filtered sync leaves a resume cursor in the shared checkpoint. A
// later unfiltered sync resumes from it and never fetches the first page, so
// it must not mark the store as a full mirror. A --full walk must.
func TestResumedSyncDoesNotRecordMirror(t *testing.T) {
	testenv.Isolate(t)
	srv := fakeBreweryAPI(t)
	t.Setenv("OPENBREWERYDB_BASE_URL", srv.URL)

	if _, err := runRoot(t, "sync", "--resources", "breweries", "--param", "by_state=s1", "--max-pages", "1", "--json"); err != nil {
		t.Fatalf("capped filtered sync: %v", err)
	}
	if complete, _ := mirrorState(t); complete {
		t.Fatal("capped filtered sync must not record a mirror")
	}
	if _, err := runRoot(t, "sync", "--resources", "breweries", "--json"); err != nil {
		t.Fatalf("resumed sync: %v", err)
	}
	if complete, n := mirrorState(t); complete {
		t.Fatalf("resumed sync recorded a mirror with %d of 150 rows", n)
	}
	if _, err := runRoot(t, "sync", "--resources", "breweries", "--full", "--json"); err != nil {
		t.Fatalf("full sync: %v", err)
	}
	complete, n := mirrorState(t)
	if !complete || n != 150 {
		t.Fatalf("full sync: complete=%v rows=%d, want true/150", complete, n)
	}
}
