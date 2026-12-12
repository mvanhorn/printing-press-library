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

// Regression: each MCP tool call built a fresh client and limiter, so calls
// were never paced against each other. Separate pacers (separate processes or
// clients) sharing one stamp dir must still be one request per second apart.
func TestDemoPacerSpacesSeparatePacers(t *testing.T) {
	dir := t.TempDir()
	var times []time.Time
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := NewDemoPacer(http.DefaultTransport, dir).(*demoPacer)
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
	if len(times) != 3 {
		t.Fatalf("got %d slots", len(times))
	}
	first, last := times[0], times[0]
	for _, ts := range times {
		if ts.Before(first) {
			first = ts
		}
		if ts.After(last) {
			last = ts
		}
	}
	if spread := last.Sub(first); spread < 1900*time.Millisecond {
		t.Fatalf("3 demo-server slots spread over %v, want >= ~2s", spread)
	}
}

func TestDemoPacerLeavesOtherHostsAlone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	rt := NewDemoPacer(http.DefaultTransport, t.TempDir())
	start := time.Now()
	for i := 0; i < 3; i++ {
		req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
		resp, err := rt.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	if el := time.Since(start); el > 500*time.Millisecond {
		t.Fatalf("self-hosted requests were paced: %v", el)
	}
	if !isPublicOSRMHost("Router.Project-OSRM.org.") || isPublicOSRMHost("osrm.example.com") {
		t.Fatal("host match wrong")
	}
}
