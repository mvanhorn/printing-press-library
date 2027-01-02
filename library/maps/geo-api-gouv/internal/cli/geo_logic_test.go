// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"math"
	"testing"
)

func TestNormalizeGeoName(t *testing.T) {
	cases := map[string]string{
		"Saint-Étienne":     "saint etienne",
		"St Etienne":        "saint etienne",
		"ste-maxime":        "sainte maxime",
		"  L'Haÿ-les-Roses": "l hay les roses",
		"PARIS":             "paris",
	}
	for in, want := range cases {
		if got := normalizeGeoName(in); got != want {
			t.Errorf("normalizeGeoName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestExpandSaintAbbrev(t *testing.T) {
	cases := map[string]string{
		"St Etienne":  "Saint Etienne",
		"Ste. Maxime": "Sainte Maxime",
		"Stains":      "Stains",
		"Paris":       "Paris",
		"st-malo":     "Saint-malo",
		"Stéphane":    "Stéphane",
		"Éste":        "Éste",
		"St.Étienne":  "Saint Étienne",
	}
	for in, want := range cases {
		if got := expandSaintAbbrev(in); got != want {
			t.Errorf("expandSaintAbbrev(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeTerritoryCode(t *testing.T) {
	ok := map[string]string{"2a": "2A", " 35 ": "35", "1": "01", "974": "974", "": ""}
	for in, want := range ok {
		if got, err := normalizeTerritoryCode("dept", in); err != nil || got != want {
			t.Errorf("normalizeTerritoryCode(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"2C", "abc", "1234"} {
		if _, err := normalizeTerritoryCode("dept", bad); err == nil {
			t.Errorf("normalizeTerritoryCode(%q) should fail", bad)
		}
	}
}

func TestBuildResolveResultExactFirstAndAmbiguity(t *testing.T) {
	cands := []resolveCandidate{
		{Nom: "Parisot", Code: "81202", Population: 1033},
		{Nom: "Paris", Code: "75056", Population: 2103778},
	}
	res := buildResolveResult("paris", cands, 5)
	if res.Match == nil || res.Match.Code != "75056" || res.Ambiguous || res.ExactMatches != 1 {
		t.Fatalf("unexpected result: %+v", res)
	}
	twins := []resolveCandidate{
		{Nom: "Saint-Denis", Code: "93066", Population: 150000},
		{Nom: "Saint-Denis", Code: "97411", Population: 155634},
		{Nom: "Saint-Denis-de-Pile", Code: "33393", Population: 5000},
	}
	res = buildResolveResult("saint denis", twins, 2)
	if !res.Ambiguous || res.ExactMatches != 2 || res.Match.Code != "97411" || len(res.Candidates) != 2 {
		t.Fatalf("expected ambiguous with populous twin first, got %+v", res)
	}
	res = buildResolveResult("zzz", nil, 5)
	if res.Match != nil || res.Candidates == nil || len(res.Candidates) != 0 {
		t.Fatalf("expected empty non-nil candidates, got %+v", res)
	}
}

func TestClassifyPostcodePair(t *testing.T) {
	communes := []postcodeCommune{{Code: "42218", Nom: "Saint-Étienne"}}
	if got := classifyPostcodePair("42000", "St Etienne", communes); got.Status != "ok" || got.Match.Code != "42218" {
		t.Fatalf("want ok, got %+v", got)
	}
	if got := classifyPostcodePair("42000", "Lyon", communes); got.Status != "mismatch" || got.Match != nil || len(got.Candidates) != 1 {
		t.Fatalf("want mismatch, got %+v", got)
	}
	if got := classifyPostcodePair("00000", "X", nil); got.Status != "unknown_cp" {
		t.Fatalf("want unknown_cp, got %+v", got)
	}
}

func TestSplitPostcodePair(t *testing.T) {
	cases := []struct{ in, cp, city string }{
		{"69003,Lyon", "69003", "Lyon"},
		{"42000; St Etienne", "42000", "St Etienne"},
		{"75001 Paris", "75001", "Paris"},
	}
	for _, c := range cases {
		cp, city, ok := splitPostcodePair(c.in)
		if !ok || cp != c.cp || city != c.city {
			t.Errorf("splitPostcodePair(%q) = %q,%q,%v", c.in, cp, city, ok)
		}
	}
	if _, _, ok := splitPostcodePair("75001"); ok {
		t.Error("single token should not parse")
	}
}

func sampleCommunes() []geoCommune {
	return []geoCommune{
		{Code: "A", Nom: "Big", CodeDepartement: "35", Population: 1000, Surface: 100, Centre: &geoPoint{Coordinates: []float64{-1.68, 48.11}}},
		{Code: "B", Nom: "Dense", CodeDepartement: "35", Population: 500, Surface: 10, Centre: &geoPoint{Coordinates: []float64{-1.60, 48.11}}},
		{Code: "C", Nom: "Small", CodeDepartement: "35", Population: 10, Surface: 1000, Centre: &geoPoint{Coordinates: []float64{-2.50, 48.50}}},
	}
}

func TestRankCommunes(t *testing.T) {
	rows := rankCommunes(sampleCommunes(), "population", false, 2)
	if len(rows) != 2 || rows[0].Code != "A" || rows[1].Code != "B" || rows[0].Rank != 1 {
		t.Fatalf("population rank wrong: %+v", rows)
	}
	rows = rankCommunes(sampleCommunes(), "density", false, 0)
	if rows[0].Code != "B" || rows[0].DensityPerKm2 != 5000 {
		t.Fatalf("density rank wrong: %+v", rows)
	}
	rows = rankCommunes(sampleCommunes(), "surface", true, 1)
	if rows[0].Code != "B" {
		t.Fatalf("ascending surface wrong: %+v", rows)
	}
	if got := rankCommunes(nil, "population", false, 5); got == nil || len(got) != 0 {
		t.Fatalf("empty input should give empty slice, got %#v", got)
	}
}

func TestComputeRollup(t *testing.T) {
	r := computeRollup(sampleCommunes())
	if r.Communes != 3 || r.Population != 1510 || r.MedianCommunePopulation != 500 {
		t.Fatalf("rollup totals wrong: %+v", r)
	}
	if r.Largest.Code != "A" || r.Smallest.Code != "C" {
		t.Fatalf("largest/smallest wrong: %+v", r)
	}
	if math.Abs(r.SurfaceKm2-11.1) > 0.001 {
		t.Fatalf("surface km2 wrong: %v", r.SurfaceKm2)
	}
	if empty := computeRollup(nil); empty.Communes != 0 || empty.Largest != nil {
		t.Fatalf("empty rollup wrong: %+v", empty)
	}
}

func TestNearestCommunes(t *testing.T) {
	rows := nearestCommunes(sampleCommunes(), 48.11, -1.68, 10, 0, 0)
	if len(rows) != 2 || rows[0].Code != "A" || rows[1].Code != "B" {
		t.Fatalf("radius filter wrong: %+v", rows)
	}
	rows = nearestCommunes(sampleCommunes(), 48.11, -1.68, 0, 100, 5)
	if len(rows) != 2 {
		t.Fatalf("min-pop filter wrong: %+v", rows)
	}
	if d := haversineKm(48.8566, 2.3522, 45.7640, 4.8357); d < 390 || d > 395 {
		t.Fatalf("Paris-Lyon distance %v out of range", d)
	}
}

func TestClassifyInseeCodes(t *testing.T) {
	current := map[string]geoCommune{"01262": {Code: "01262", Nom: "Montluel"}, "75056": {Code: "75056", Nom: "Paris"}}
	former := map[string]auditFormer{"01120": {Code: "01120", Nom: "Cordieux", Type: "commune-associee", ChefLieu: "01262"}}
	res := classifyInseeCodes([]string{"75056", "01120", "99999"}, current, former, true)
	if res.Summary != (auditSummary{Current: 1, Merged: 1, Unknown: 1}) {
		t.Fatalf("summary wrong: %+v", res.Summary)
	}
	if res.Codes[1].CurrentCode != "01262" || res.Codes[1].CurrentNom != "Montluel" {
		t.Fatalf("merged mapping wrong: %+v", res.Codes[1])
	}
}
