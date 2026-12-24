// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// Separate pacers (separate processes or clients) sharing one stamp dir must
// still be spaced one interval apart.
func TestWikimediaPacerSpacesSeparatePacers(t *testing.T) {
	dir := t.TempDir()
	var times []time.Time
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := NewWikimediaPacer(http.DefaultTransport, dir).(*wikimediaPacer)
			if err := p.wait(context.Background()); err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			times = append(times, time.Now())
			mu.Unlock()
		}()
	}
	wg.Wait()
	first, last := times[0], times[0]
	for _, ts := range times {
		if ts.Before(first) {
			first = ts
		}
		if ts.After(last) {
			last = ts
		}
	}
	if spread := last.Sub(first); spread < 2*MinWikimediaInterval-100*time.Millisecond {
		t.Fatalf("3 slots spread over %v, want >= ~%v", spread, 2*MinWikimediaInterval)
	}
}

func TestWikimediaPacerLeavesOtherHostsAlone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	rt := NewWikimediaPacer(http.DefaultTransport, t.TempDir())
	start := time.Now()
	for i := 0; i < 3; i++ {
		req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
		resp, err := rt.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	if el := time.Since(start); el > 800*time.Millisecond {
		t.Fatalf("non-Wikimedia requests were paced: %v", el)
	}
	if !isWikimediaHost("Wikimedia.org.") || !isWikimediaHost("api.wikimedia.org") || isWikimediaHost("notwikimedia.org") {
		t.Fatal("host match wrong")
	}
}
