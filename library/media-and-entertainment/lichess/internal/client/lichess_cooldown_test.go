// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/lichess/internal/config"
)

func resetLichessCooldown(t *testing.T) {
	t.Helper()
	lichessCooldownMu.Lock()
	lichessCooldownUntil = time.Time{}
	lichessCooldownMu.Unlock()
	t.Cleanup(func() {
		lichessCooldownMu.Lock()
		lichessCooldownUntil = time.Time{}
		lichessCooldownMu.Unlock()
	})
}

// A 429 seen by one caller must hold back every other caller's next send
// until the shared cooldown expires, not only the caller that got the 429.
func TestLichess429CooldownIsShared(t *testing.T) {
	resetLichessCooldown(t)
	var mu sync.Mutex
	var rateLimitedAt, secondAt time.Time
	got429 := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/first" {
			rateLimitedAt = time.Now()
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limited"}`))
			return
		}
		secondAt = time.Now()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	first := New(&config.Config{BaseURL: server.URL}, 5*time.Second, 0)
	first.HTTPClient = server.Client()
	first.NoCache = true
	second := New(&config.Config{BaseURL: server.URL}, 5*time.Second, 0)
	second.HTTPClient = server.Client()
	second.NoCache = true

	go func() {
		// The first caller gives up while it waits out its own retry.
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		go func() {
			for {
				mu.Lock()
				done := !rateLimitedAt.IsZero()
				mu.Unlock()
				if done {
					close(got429)
					return
				}
				time.Sleep(5 * time.Millisecond)
			}
		}()
		_, _ = first.Get(ctx, "/first", nil)
	}()
	<-got429
	if _, err := second.Get(context.Background(), "/second", nil); err != nil {
		t.Fatalf("second request failed: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if gap := secondAt.Sub(rateLimitedAt); gap < 900*time.Millisecond {
		t.Fatalf("second request sent %s after the 429; want it held for the shared ~1s cooldown", gap)
	}
}

func TestLichessCooldownForDefaultsToOneMinute(t *testing.T) {
	if got := lichessCooldownFor("", 0, time.Now()); got < lichessRateLimitCooldown {
		t.Fatalf("cooldown without Retry-After = %s, want >= %s", got, lichessRateLimitCooldown)
	}
	if got := lichessCooldownFor("2", 0, time.Now()); got != 2*time.Second {
		t.Fatalf("cooldown with Retry-After 2 = %s, want 2s", got)
	}
}

func TestWaitLichessCooldownHonorsContext(t *testing.T) {
	resetLichessCooldown(t)
	noteLichessCooldown(time.Hour)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := waitLichessCooldown(ctx); err == nil {
		t.Fatal("waitLichessCooldown should return when the context ends")
	}
}
