// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"math"
	"testing"
)

func fp(v float64) *float64 { return &v }
func sp(v string) *string   { return &v }

func TestHaversineKm(t *testing.T) {
	// Portland, OR to Seattle, WA is about 233 km.
	d := haversineKm(45.5231, -122.6765, 47.6062, -122.3321)
	if math.Abs(d-233) > 3 {
		t.Fatalf("haversine Portland-Seattle = %.1f km, want ~233", d)
	}
	if haversineKm(1, 1, 1, 1) != 0 {
		t.Fatal("zero distance expected")
	}
}

func TestParseDistanceKm(t *testing.T) {
	cases := map[string]float64{"5km": 5, "3mi": 4.828032, "800m": 0.8, "2": 2, " 1.5KM ": 1.5}
	for in, want := range cases {
		got, err := parseDistanceKm(in)
		if err != nil || math.Abs(got-want) > 1e-6 {
			t.Fatalf("parseDistanceKm(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "abc", "-1km", "0"} {
		if _, err := parseDistanceKm(bad); err == nil {
			t.Fatalf("parseDistanceKm(%q) should fail", bad)
		}
	}
}

func TestPlanCrawlNearestNeighbor(t *testing.T) {
	cands := []breweryHit{
		{Name: "far", Latitude: fp(0), Longitude: fp(0.03)},
		{Name: "near", Latitude: fp(0), Longitude: fp(0.01)},
		{Name: "mid", Latitude: fp(0), Longitude: fp(0.02)},
	}
	stops := planCrawl(0, 0, cands, 2)
	if len(stops) != 2 || stops[0].Brewery.Name != "near" || stops[1].Brewery.Name != "mid" {
		t.Fatalf("unexpected order: %+v", stops)
	}
	if stops[1].CumulKm <= stops[0].CumulKm {
		t.Fatal("cumulative distance must grow")
	}
}

func TestDiffBreweries(t *testing.T) {
	base := map[string]brewery{
		"a": {ID: "a", Name: "A", BreweryType: "micro", City: "X", Latitude: fp(1), Longitude: fp(1)},
		"b": {ID: "b", Name: "B", BreweryType: "micro", City: "X"},
		"c": {ID: "c", Name: "C", BreweryType: "brewpub", City: "X", Address1: sp("1 Main")},
	}
	cur := map[string]brewery{
		"a": {ID: "a", Name: "A", BreweryType: "closed", City: "X", Latitude: fp(1), Longitude: fp(1)},
		"c": {ID: "c", Name: "C", BreweryType: "brewpub", City: "X", Address1: sp("9 Elm")},
		"d": {ID: "d", Name: "D", BreweryType: "nano", City: "Y"},
	}
	v := diffBreweries(base, cur, 0)
	if len(v.Added) != 1 || v.Added[0].ID != "d" {
		t.Fatalf("added = %+v", v.Added)
	}
	if len(v.Removed) != 1 || v.Removed[0].ID != "b" {
		t.Fatalf("removed = %+v", v.Removed)
	}
	if len(v.Closed) != 1 || v.Closed[0].Was != "micro" {
		t.Fatalf("closed = %+v", v.Closed)
	}
	if len(v.Moved) != 1 || v.Moved[0].ID != "c" {
		t.Fatalf("moved = %+v", v.Moved)
	}
}

func TestGapReasons(t *testing.T) {
	b := brewery{Country: "United States", PostalCode: "1234", Latitude: fp(0), Longitude: fp(0)}
	got := gapReasons(b)
	want := []string{"coords", "phone", "website", "postal"}
	if len(got) != len(want) {
		t.Fatalf("gapReasons = %v, want %v", got, want)
	}
	ok := brewery{Country: "United States", PostalCode: "97201-1234", Latitude: fp(45), Longitude: fp(-122), Phone: sp("5035550100"), WebsiteURL: sp("https://x")}
	if r := gapReasons(ok); len(r) != 0 {
		t.Fatalf("complete brewery flagged: %v", r)
	}
}

func TestGridCellGroupsNearbyPoints(t *testing.T) {
	a := gridCell(45.52, -122.67, 25)
	b := gridCell(45.53, -122.68, 25)
	c := gridCell(39.75, -104.99, 25)
	if a != b {
		t.Fatal("points 1 km apart should share a 25 km cell")
	}
	if a == c {
		t.Fatal("Portland and Denver must not share a cell")
	}
}

func TestDiffBreweriesTruncationKeepsCounts(t *testing.T) {
	cur := map[string]brewery{}
	for _, id := range []string{"a", "b", "c"} {
		cur[id] = brewery{ID: id, Name: id, BreweryType: "micro"}
	}
	v := diffBreweries(map[string]brewery{}, cur, 2)
	if v.AddedCount != 3 || len(v.Added) != 2 || !v.Truncated {
		t.Fatalf("added_count=%d len=%d truncated=%v", v.AddedCount, len(v.Added), v.Truncated)
	}
}

func TestDiffAddressFillInIsNotMove(t *testing.T) {
	base := map[string]brewery{"a": {ID: "a", City: "X"}}
	cur := map[string]brewery{"a": {ID: "a", City: "X", Address1: sp("1 Main")}}
	if v := diffBreweries(base, cur, 0); v.MovedCount != 0 {
		t.Fatalf("address fill-in counted as move: %+v", v.Moved)
	}
}

func TestPickFilterMatch(t *testing.T) {
	f := pickFilter{City: "san_diego", State: "California", Type: "micro"}
	ok := brewery{City: "San Diego", StateProvince: "california", BreweryType: "micro"}
	if !f.match(ok) {
		t.Fatal("underscore/case-insensitive city and state should match")
	}
	closed := ok
	closed.BreweryType = "closed"
	if (pickFilter{City: "san diego"}).match(closed) {
		t.Fatal("closed breweries are excluded by default")
	}
	if !(pickFilter{City: "san diego", IncludeClosed: true}).match(closed) {
		t.Fatal("--include-closed should allow closed breweries")
	}
}

func TestRadiusLocalFilters(t *testing.T) {
	q := radiusQuery{Lat: 0, Lng: 0, RadiusKm: 2}
	in := brewery{ID: "in", BreweryType: "micro", Latitude: fp(0), Longitude: fp(0.01)}
	closed := brewery{ID: "closed", BreweryType: "closed", Latitude: fp(0), Longitude: fp(0.01)}
	out := brewery{ID: "out", BreweryType: "micro", Latitude: fp(0), Longitude: fp(0.5)}
	for _, tc := range []struct {
		b    brewery
		want bool
	}{{in, true}, {closed, false}, {out, false}} {
		_, km := tc.b.hitFrom(q.Lat, q.Lng)
		got := km <= q.RadiusKm && q.keep(tc.b)
		if got != tc.want {
			t.Fatalf("%s: got %v want %v", tc.b.ID, got, tc.want)
		}
	}
}
