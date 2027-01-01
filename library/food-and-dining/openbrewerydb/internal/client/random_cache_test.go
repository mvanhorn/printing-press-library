// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/openbrewerydb/internal/cliutil/testenv"
	"github.com/mvanhorn/printing-press-library/library/food-and-dining/openbrewerydb/internal/config"
)

func TestRandomBreweriesBypassResponseCache(t *testing.T) {
	testenv.Isolate(t)
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"x"}]`))
	}))
	defer server.Close()
	c := New(&config.Config{BaseURL: server.URL}, time.Second, 0)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if _, err := c.Get(ctx, "/breweries/random", map[string]string{"size": "3"}); err != nil {
			t.Fatal(err)
		}
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("random hit the server %d times, want 2 (no response cache)", got)
	}
	for i := 0; i < 2; i++ {
		if _, err := c.Get(ctx, "/breweries", map[string]string{"per_page": "3"}); err != nil {
			t.Fatal(err)
		}
	}
	if got := hits.Load(); got != 3 {
		t.Fatalf("list should be cached after the first call; server hits = %d, want 3", got)
	}
}
