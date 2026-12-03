// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.

//go:build unix

package pace

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

type countingRT struct{ n int }

func (c *countingRT) RoundTrip(*http.Request) (*http.Response, error) {
	c.n++
	return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
}

func TestRoundTripPacesOnlyTheSportsDB(t *testing.T) {
	base := &countingRT{}
	tr := &Transport{Base: base, Gap: 150 * time.Millisecond, StatePath: filepath.Join(t.TempDir(), "pace")}
	start := time.Now()
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest("GET", "https://www.thesportsdb.com/api/v1/json/123/all_sports.php", nil)
		if _, err := tr.RoundTrip(req); err != nil {
			t.Fatal(err)
		}
	}
	if el := time.Since(start); el < 300*time.Millisecond {
		t.Errorf("3 paced requests took %v, want at least 300ms", el)
	}
	start = time.Now()
	other := httptest.NewRequest("GET", "http://127.0.0.1/x", nil)
	if _, err := tr.RoundTrip(other); err != nil {
		t.Fatal(err)
	}
	if el := time.Since(start); el > 100*time.Millisecond {
		t.Errorf("other host was paced (%v)", el)
	}
	if base.n != 4 {
		t.Errorf("base called %d times, want 4", base.n)
	}
}

func TestWaitStopsOnCancel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pace")
	tr := &Transport{Base: &countingRT{}, Gap: time.Hour, StatePath: path}
	first := httptest.NewRequest("GET", "https://www.thesportsdb.com/x", nil)
	if _, err := tr.RoundTrip(first); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	second := httptest.NewRequest("GET", "https://www.thesportsdb.com/x", nil).WithContext(ctx)
	start := time.Now()
	if _, err := tr.RoundTrip(second); err == nil {
		t.Fatal("a request queued behind a long gap must fail when cancelled")
	}
	if el := time.Since(start); el > time.Second {
		t.Errorf("cancelled request returned after %v", el)
	}
}
