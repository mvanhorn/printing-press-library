// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import (
	"net/http"
	"testing"
	"time"
)

func TestPolicyRateLimit(t *testing.T) {
	cases := []struct {
		base string
		in   float64
		want float64
	}{
		{"https://nominatim.openstreetmap.org", 0, 1},
		{"https://nominatim.openstreetmap.org", 50, 1},
		{"https://Nominatim.OpenStreetMap.org/", 0.5, 0.5},
		{"http://localhost:8080", 0, 0},
		{"https://geo.example.org", 20, 20},
	}
	for _, tc := range cases {
		if got := policyRateLimit(tc.base, tc.in); got != tc.want {
			t.Errorf("policyRateLimit(%q, %v) = %v, want %v", tc.base, tc.in, got, tc.want)
		}
	}
}

func TestSetBaseURLReappliesPublicCeiling(t *testing.T) {
	c := &Client{BaseURL: "http://localhost:8080", limiter: newRateLimiter(0)}
	c.SetBaseURL("https://nominatim.openstreetmap.org/")
	if got := c.RateLimit(); got != 1 {
		t.Fatalf("rate after switching to public server = %v, want 1", got)
	}
	if c.BaseURL != "https://nominatim.openstreetmap.org" {
		t.Fatalf("BaseURL = %q", c.BaseURL)
	}
}

type countingTransport struct{ calls int }

func (c *countingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.calls++
	return &http.Response{StatusCode: 200, Body: http.NoBody, Header: http.Header{}}, nil
}

func TestPublicPacerSpacesPublicRequests(t *testing.T) {
	dir := t.TempDir()
	inner := &countingTransport{}
	rt := NewPublicPacer(inner, dir)
	start := time.Now()
	for i := 0; i < 2; i++ {
		req, _ := http.NewRequest(http.MethodGet, "https://nominatim.openstreetmap.org/status", nil)
		if _, err := rt.RoundTrip(req); err != nil {
			t.Fatal(err)
		}
	}
	if elapsed := time.Since(start); elapsed < 900*time.Millisecond {
		t.Fatalf("two public requests took %v, want >= ~1s", elapsed)
	}
	// A second pacer (another process) sharing the stamp dir must also wait.
	rt2 := NewPublicPacer(inner, dir)
	start = time.Now()
	req, _ := http.NewRequest(http.MethodGet, "https://nominatim.openstreetmap.org/status", nil)
	if _, err := rt2.RoundTrip(req); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 800*time.Millisecond {
		t.Fatalf("cross-pacer request waited %v, want ~1s", elapsed)
	}
	// Other hosts are not paced.
	start = time.Now()
	req, _ = http.NewRequest(http.MethodGet, "http://localhost:8080/status", nil)
	if _, err := rt2.RoundTrip(req); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 200*time.Millisecond {
		t.Fatal("self-hosted request should not be paced")
	}
	if inner.calls != 4 {
		t.Fatalf("inner calls = %d, want 4", inner.calls)
	}
}

func TestIsPublicNominatimTrailingDot(t *testing.T) {
	for _, u := range []string{"https://nominatim.openstreetmap.org./", "https://Nominatim.OpenStreetMap.org:443/x"} {
		if !IsPublicNominatim(u) {
			t.Fatalf("%s should be treated as the public server", u)
		}
	}
	if IsPublicNominatim("https://nominatim.example.org") {
		t.Fatal("self-hosted host misdetected as public")
	}
}
