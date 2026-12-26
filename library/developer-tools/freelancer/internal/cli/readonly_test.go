// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/freelancer/internal/client"
	"github.com/mvanhorn/printing-press-library/library/developer-tools/freelancer/internal/config"
)

// Every client the CLI builds goes through ApplyClientHooks. After it, write
// methods must be refused before they reach the network, and GET must pass.
func TestClientHooksRefuseWrites(t *testing.T) {
	var gets, writes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			gets.Add(1)
		} else {
			writes.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"success","result":{}}`))
	}))
	defer srv.Close()

	c := client.New(&config.Config{}, 5*time.Second, 0)
	c.BaseURL = srv.URL
	c.HTTPClient = srv.Client()
	c.NoCache = true
	if err := ApplyClientHooks(c); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	body := map[string]string{"a": "b"}
	if _, _, err := c.Post(ctx, "/x", body); !errors.Is(err, errReadOnly) {
		t.Errorf("POST: want errReadOnly, got %v", err)
	}
	if _, _, err := c.Put(ctx, "/x", body); !errors.Is(err, errReadOnly) {
		t.Errorf("PUT: want errReadOnly, got %v", err)
	}
	if _, _, err := c.Patch(ctx, "/x", body); !errors.Is(err, errReadOnly) {
		t.Errorf("PATCH: want errReadOnly, got %v", err)
	}
	if _, _, err := c.Delete(ctx, "/x"); !errors.Is(err, errReadOnly) {
		t.Errorf("DELETE: want errReadOnly, got %v", err)
	}
	if n := writes.Load(); n != 0 {
		t.Fatalf("write methods reached the server %d times", n)
	}
	if _, err := c.Get(ctx, "/x", nil); err != nil {
		t.Fatalf("GET: %v", err)
	}
	if n := gets.Load(); n != 1 {
		t.Fatalf("GET reached the server %d times, want 1", n)
	}
}
