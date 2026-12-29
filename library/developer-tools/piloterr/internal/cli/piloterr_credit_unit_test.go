// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// reopenStore drops the per-process store handle, as a new CLI run would.
func reopenStore(t *testing.T) {
	t.Helper()
	piloterrStoreMu.Lock()
	defer piloterrStoreMu.Unlock()
	path := piloterrDBPath()
	if db, ok := piloterrStores[path]; ok {
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		delete(piloterrStores, path)
	}
}

// A store written before the December 2026 credit unit holds 1 to 3 credits
// per call. Upgrading must convert those rows once, so totals stay in one unit.
func TestHistoryConvertsOldCreditUnit(t *testing.T) {
	setupMock(t, func(r *http.Request) (int, string) {
		return 200, `{"organic_results":[{"position":1,"title":"A","link":"https://a.example/","domain":"a.example"}]}`
	})
	ctx := context.Background()
	db := piloterrStore(ctx)
	if db == nil {
		t.Fatal("no local store")
	}
	for _, c := range []int{1, 2, 3, 0} {
		if err := insertRequest(ctx, db, requestRow{Path: "/v2/google/search", Status: 200, Credits: c}, "old", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.DB().Exec(`INSERT INTO piloterr_companies (domain, credits) VALUES ('old.example', 14)`); err != nil {
		t.Fatal(err)
	}
	reopenStore(t)

	if out, err := runPiloterr(t, "google", "search", "--query", "new", "--json"); err != nil {
		t.Fatalf("search: %v\n%s", err, out)
	}
	// Twice: a second open must not convert again.
	for i := 0; i < 2; i++ {
		reopenStore(t)
		out, err := runPiloterr(t, "history", "--credits", "--json")
		if err != nil {
			t.Fatalf("history: %v\n%s", err, out)
		}
		var env struct {
			Credits int `json:"credits"`
			Results struct {
				Credits int `json:"credits"`
			} `json:"results"`
		}
		if err := json.NewDecoder(strings.NewReader(out[strings.Index(out, "{"):])).Decode(&env); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if got := env.Credits + env.Results.Credits; got != 700 {
			t.Fatalf("open %d: credits = %d, want 700 (100+200+300 converted, 100 new)\n%s", i+1, got, out)
		}
	}
	db = piloterrStore(ctx)
	var company int
	if err := db.DB().QueryRow(`SELECT credits FROM piloterr_companies WHERE domain = 'old.example'`).Scan(&company); err != nil {
		t.Fatal(err)
	}
	if company != 1400 {
		t.Errorf("company credits = %d, want 1400", company)
	}
}
