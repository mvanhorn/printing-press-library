// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.

package pace

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestNextSlot(t *testing.T) {
	now := time.Unix(1000, 0)
	cases := []struct {
		name string
		last time.Time
		want time.Duration
	}{
		{"never", time.Time{}, 0},
		{"long ago", now.Add(-5 * time.Second), 0},
		{"half a gap ago", now.Add(-time.Second), time.Second},
		{"clock went back", now.Add(time.Minute), 2 * time.Second},
	}
	for _, c := range cases {
		if got := nextSlot(c.last, now, 2*time.Second); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestReadLast(t *testing.T) {
	if !readLast([]byte("junk")).IsZero() || !readLast(nil).IsZero() {
		t.Error("broken state must read as never")
	}
	if readLast([]byte("1000000000")).UnixNano() != 1000000000 {
		t.Error("stored nanoseconds not read back")
	}
}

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
