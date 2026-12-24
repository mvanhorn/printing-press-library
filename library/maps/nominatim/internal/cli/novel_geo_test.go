// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"math"
	"strings"
	"testing"
)

func TestParseCoordinate(t *testing.T) {
	cases := []struct {
		in       string
		lat, lon float64
		isCoord  bool
		wantErr  bool
	}{
		{"45.5152,-122.6784", 45.5152, -122.6784, true, false},
		{"-33.8568 151.2153", -33.8568, 151.2153, true, false},
		{`48°51'30"N 2°17'40"E`, 48.858333, 2.294444, true, false},
		{"33°52'S 151°12'E", -33.866667, 151.2, true, false},
		{"Eiffel Tower", 0, 0, false, false},
		{"95,10", 0, 0, true, true},
	}
	for _, tc := range cases {
		lat, lon, isCoord, err := parseCoordinate(tc.in)
		if isCoord != tc.isCoord || (err != nil) != tc.wantErr {
			t.Fatalf("parseCoordinate(%q) isCoord=%v err=%v", tc.in, isCoord, err)
		}
		if tc.isCoord && !tc.wantErr && (math.Abs(lat-tc.lat) > 1e-4 || math.Abs(lon-tc.lon) > 1e-4) {
			t.Errorf("parseCoordinate(%q) = %v,%v want %v,%v", tc.in, lat, lon, tc.lat, tc.lon)
		}
	}
}

func TestHaversineAndBearing(t *testing.T) {
	// Eiffel Tower to Louvre is about 3.2 km, heading roughly east.
	d := haversineMeters(48.8582599, 2.2945006, 48.8611473, 2.3380277)
	if d < 3150 || d > 3250 {
		t.Fatalf("distance = %v m, want ~3200", d)
	}
	if got := compassPoint(initialBearing(48.8582599, 2.2945006, 48.8611473, 2.3380277)); got != "E" {
		t.Fatalf("compass = %s, want E", got)
	}
	if haversineMeters(10, 10, 10, 10) != 0 {
		t.Fatal("same point should be 0 m apart")
	}
}

func TestBuildWhereLabel(t *testing.T) {
	addr := map[string]string{"suburb": "Downtown", "city": "Portland", "county": "Multnomah County", "state": "Oregon", "country": "United States"}
	if got := buildWhereLabel(addr, whereLevels["neighborhood"].chains); got != "Downtown, Portland, Oregon, United States" {
		t.Fatalf("neighborhood label = %q", got)
	}
	if got := buildWhereLabel(addr, whereLevels["country"].chains); got != "United States" {
		t.Fatalf("country label = %q", got)
	}
	// City-states repeat names; the label must not.
	sg := map[string]string{"city": "Singapore", "country": "Singapore"}
	if got := buildWhereLabel(sg, whereLevels["city"].chains); got != "Singapore" {
		t.Fatalf("city-state label = %q", got)
	}
}

func TestConfidenceReason(t *testing.T) {
	clear := []geoPlace{{OSMType: "way", OSMID: 1, Importance: 0.62, PlaceRank: 30}, {OSMType: "node", OSMID: 2, Importance: 0.2, PlaceRank: 30}}
	if r := confidenceReason(clear); r != "" {
		t.Fatalf("clear match flagged: %q", r)
	}
	ambiguous := []geoPlace{{OSMType: "relation", OSMID: 1, Importance: 0.50, PlaceRank: 16}, {OSMType: "relation", OSMID: 2, Importance: 0.49, PlaceRank: 16}}
	r := confidenceReason(ambiguous)
	if !strings.Contains(r, "R2") || !strings.Contains(r, "place_rank 16") {
		t.Fatalf("ambiguous reason = %q", r)
	}
}

func TestReadBatchInputs(t *testing.T) {
	got, err := readBatchInputs(context.Background(), "A | B||", "-", strings.NewReader("# header\nC\n\nD\n"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "A,B,C,D" {
		t.Fatalf("inputs = %v", got)
	}
}

func TestParseAgeDuration(t *testing.T) {
	if d, err := parseAgeDuration("2d"); err != nil || d.Hours() != 48 {
		t.Fatalf("2d = %v %v", d, err)
	}
	if _, err := parseAgeDuration("soon"); err == nil {
		t.Fatal("expected error for bad duration")
	}
}
