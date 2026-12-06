// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

func mustMetars(t *testing.T, s string) []awcMetar {
	t.Helper()
	var out []awcMetar
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return out
}

func TestFlexFloatAndWindDecode(t *testing.T) {
	m := mustMetars(t, `[{"icaoId":"KAAA","visib":"10+","wdir":"VRB","wspd":5,"lat":"47.5","clouds":[{"cover":"BKN","base":800},{"cover":"OVC","base":"1500"}]}]`)[0]
	if !m.Visib.Valid || m.Visib.Value != 10 || !m.Visib.Plus {
		t.Fatalf("visib = %+v", m.Visib)
	}
	if !m.Wdir.Variable {
		t.Fatalf("wdir should be variable")
	}
	if m.Lat.Value != 47.5 {
		t.Fatalf("lat = %v", m.Lat.Value)
	}
	if c, ok := ceilingFt(m.Clouds, m.VertVis); !ok || c != 800 {
		t.Fatalf("ceiling = %v %v", c, ok)
	}
	if v, ok := parseFraction("1 1/2"); !ok || v != 1.5 {
		t.Fatalf("fraction = %v", v)
	}
}

func TestFlightCategoryThresholds(t *testing.T) {
	cases := []struct {
		ceil float64
		vis  float64
		want string
	}{
		{400, 10, "LIFR"}, {800, 10, "IFR"}, {3000, 10, "MVFR"}, {5000, 6, "VFR"}, {5000, 0.5, "LIFR"}, {5000, 4, "MVFR"},
	}
	for _, c := range cases {
		if got := flightCategory(c.ceil, true, c.vis, true); got != c.want {
			t.Errorf("flightCategory(%v,%v) = %s, want %s", c.ceil, c.vis, got, c.want)
		}
	}
	if got := flightCategory(0, false, 0, false); got != "" {
		t.Errorf("no data should be unknown, got %q", got)
	}
}

func TestWindComponents(t *testing.T) {
	head, cross, side := windComponents(190, 20, 160)
	if math.Abs(head-17.3) > 0.1 || math.Abs(cross-10) > 0.1 || side != "right" {
		t.Fatalf("components = %v %v %s", head, cross, side)
	}
	head, _, _ = windComponents(340, 10, 160)
	if head >= 0 {
		t.Fatalf("expected tailwind, got head %v", head)
	}
}

func TestCrosswindPicksIntoWindRunway(t *testing.T) {
	ap := awcAirport{IcaoID: "KAAA", Runways: []awcRunway{{ID: "16/34", Dimension: "8000x150", Alignment: flexFloat{Value: 160, Valid: true}}}}
	m := mustMetars(t, `[{"icaoId":"KAAA","wdir":180,"wspd":15,"wgst":25}]`)[0]
	res := computeCrosswind(ap, m, "", 8)
	if res.BestRunway != "16" {
		t.Fatalf("best runway = %q, want 16", res.BestRunway)
	}
	if len(res.Runways) != 2 || !res.Runways[1].Tailwind {
		t.Fatalf("runway 34 should be a tailwind: %+v", res.Runways)
	}
	if !res.Runways[0].ExceedsMax {
		t.Fatalf("gust crosswind (8.6 kt) above 8 kt should be flagged")
	}
	calm := mustMetars(t, `[{"icaoId":"KAAA","wdir":0,"wspd":0}]`)[0]
	if r := computeCrosswind(ap, calm, "", 0); r.BestRunway != "" {
		t.Fatalf("calm wind must not invent a best runway, got %q", r.BestRunway)
	}
	if r := computeCrosswind(ap, m, "34", 0); len(r.Runways) != 1 || r.Runways[0].Runway != "34" {
		t.Fatalf("runway filter failed: %+v", r.Runways)
	}
}

func TestCategoriesSortsWorstFirstAndFilters(t *testing.T) {
	metars := mustMetars(t, `[
	 {"icaoId":"KVFR","fltCat":"VFR","obsTime":2},
	 {"icaoId":"KIFR","fltCat":"IFR","obsTime":2,"clouds":[{"cover":"OVC","base":700}]},
	 {"icaoId":"KLIF","fltCat":"LIFR","obsTime":2},
	 {"icaoId":"KIFR","fltCat":"VFR","obsTime":1}]`)
	res := buildCategories(metars, "IFR", 0)
	if res.StationsScanned != 3 {
		t.Fatalf("scanned = %d, want 3 (latest per station)", res.StationsScanned)
	}
	if len(res.Stations) != 2 || res.Stations[0].IcaoID != "KLIF" || res.Stations[1].IcaoID != "KIFR" {
		t.Fatalf("stations = %+v", res.Stations)
	}
	if res.Counts["VFR"] != 1 || res.Counts["IFR"] != 1 {
		t.Fatalf("counts = %v", res.Counts)
	}
	if none := buildCategories(metars, "LIFR", 0); len(none.Stations) != 1 {
		t.Fatalf("LIFR filter = %+v", none.Stations)
	}
}

func TestTrendDetectsDeteriorationAndFog(t *testing.T) {
	metars := mustMetars(t, `[
	 {"icaoId":"KAAA","obsTime":7200,"fltCat":"IFR","temp":6,"dewp":5.5,"altim":1010,"clouds":[{"cover":"OVC","base":600}]},
	 {"icaoId":"KAAA","obsTime":0,"fltCat":"VFR","temp":9,"dewp":5,"altim":1014}]`)
	res := buildTrend(metars, 2)
	if res.CategoryFrom != "VFR" || res.CategoryNow != "IFR" || res.CategoryDirection != "deteriorating" {
		t.Fatalf("categories = %s %s %s", res.CategoryFrom, res.CategoryNow, res.CategoryDirection)
	}
	if res.PressureHPaPerHr == nil || *res.PressureHPaPerHr != -2 {
		t.Fatalf("pressure tendency = %v", res.PressureHPaPerHr)
	}
	if !res.FogRisk || len(res.Transitions) != 1 || res.CeilingDirection != "falling" {
		t.Fatalf("fog=%v transitions=%v ceiling=%s", res.FogRisk, res.Transitions, res.CeilingDirection)
	}
	if empty := buildTrend(nil, 6); empty.Observations != 0 || len(empty.Series) != 0 {
		t.Fatalf("empty trend should report zero observations")
	}
}

func TestAlternatesFiltersRadiusRunwayAndCategory(t *testing.T) {
	target := awcAirport{IcaoID: "KAAA", Lat: flexFloat{Value: 45, Valid: true}, Lon: flexFloat{Value: -122, Valid: true}}
	airports := []awcAirport{
		{IcaoID: "KNEA", Runways: []awcRunway{{ID: "1/19", Dimension: "5000x100"}}},
		{IcaoID: "KSHO", Runways: []awcRunway{{ID: "1/19", Dimension: "2000x60"}}},
		{IcaoID: "KBAD", Runways: []awcRunway{{ID: "1/19", Dimension: "9000x150"}}},
		{IcaoID: "KFAR", Runways: []awcRunway{{ID: "1/19", Dimension: "9000x150"}}},
	}
	metars := mustMetars(t, `[
	 {"icaoId":"KNEA","fltCat":"VFR","lat":45.1,"lon":-122},
	 {"icaoId":"KSHO","fltCat":"VFR","lat":45.05,"lon":-122},
	 {"icaoId":"KBAD","fltCat":"IFR","lat":45.2,"lon":-122},
	 {"icaoId":"KFAR","fltCat":"VFR","lat":47,"lon":-122},
	 {"icaoId":"KNOR","fltCat":"VFR","lat":45.1,"lon":-122.1}]`)
	res := buildAlternates(target, airports, metars, 50, "MVFR", 3000, 0)
	if len(res.Alternates) != 1 || res.Alternates[0].IcaoID != "KNEA" {
		t.Fatalf("alternates = %+v", res.Alternates)
	}
	if res.WithoutRunwayData != 1 {
		t.Fatalf("without runway data = %d", res.WithoutRunwayData)
	}
	if none := buildAlternates(target, airports, metars, 50, "VFR", 10000, 0); len(none.Alternates) != 0 || none.Note == "" {
		t.Fatalf("expected empty result with a note")
	}
}

func TestTafWindowPrevailingVsTempo(t *testing.T) {
	var taf awcTaf
	raw := `{"icaoId":"KAAA","fcsts":[
	 {"timeFrom":0,"timeTo":36000,"fcstChange":null,"visib":"6+","clouds":[{"cover":"BKN","base":4000}]},
	 {"timeFrom":3600,"timeTo":10800,"fcstChange":"TEMPO","visib":2,"clouds":[{"cover":"OVC","base":800}]},
	 {"timeFrom":36000,"timeTo":72000,"fcstChange":"FM","visib":"6+","clouds":[{"cover":"OVC","base":400}]}]}`
	if err := json.Unmarshal([]byte(raw), &taf); err != nil {
		t.Fatal(err)
	}
	res := buildTafWindow(taf, time.Unix(0, 0), time.Unix(7200, 0))
	if res.Prevailing == nil || res.Prevailing.Category != "VFR" {
		t.Fatalf("prevailing = %+v", res.Prevailing)
	}
	if res.WorstCase == nil || res.WorstCase.Category != "IFR" || !strings.HasPrefix(res.WorstCase.CategoryFrom, "TEMPO") {
		t.Fatalf("worst = %+v", res.WorstCase)
	}
	if len(res.Groups) != 2 {
		t.Fatalf("groups = %d, want 2 (FM group is outside the window)", len(res.Groups))
	}
	if out := buildTafWindow(taf, time.Unix(100000, 0), time.Unix(110000, 0)); out.Note == "" || len(out.Groups) != 0 {
		t.Fatalf("out-of-range window should be empty with a note")
	}
}

func TestPolygonsTouchRoute(t *testing.T) {
	var p awcPolygons
	if err := json.Unmarshal([]byte(`[[{"lat":0,"lon":0},{"lat":0,"lon":2},{"lat":2,"lon":2},{"lat":2,"lon":0}],[{"lat":10,"lon":10},{"lat":10,"lon":11},{"lat":11,"lon":11}]]`), &p); err != nil {
		t.Fatal(err)
	}
	if len(p) != 2 {
		t.Fatalf("polygons = %d", len(p))
	}
	if !p.touchesRoute([][2]float64{{1, 1}}, 5) {
		t.Fatalf("point inside first polygon should touch")
	}
	// Route passes 5 NM outside a long edge whose corners are far away.
	long := awcPolygons{{{Lat: flexFloat{Value: 40, Valid: true}, Lon: flexFloat{Value: -110, Valid: true}}, {Lat: flexFloat{Value: 40, Valid: true}, Lon: flexFloat{Value: -100, Valid: true}}, {Lat: flexFloat{Value: 45, Valid: true}, Lon: flexFloat{Value: -105, Valid: true}}}}
	if !long.touchesRoute([][2]float64{{39.92, -105.1}, {39.92, -104.9}}, 10) {
		t.Fatalf("route near a long edge should touch")
	}
	var m flexFloat
	if err := json.Unmarshal([]byte(`"M1/4"`), &m); err != nil || !m.Valid || m.Value != 0.25 || !m.Minus {
		t.Fatalf("M1/4 = %+v", m)
	}
	if p.touchesRoute([][2]float64{{30, 30}}, 25) {
		t.Fatalf("far point should not touch")
	}
}

func TestStripWMOHeader(t *testing.T) {
	cases := map[string]string{
		"000 UBWA90 KWBC 051325 WA 051325 SEA UA /OV SEA": "SEA UA /OV SEA",
		"UBWA90 KWBC 051325 PDX UA /OV PDX":               "PDX UA /OV PDX",
		"SEA UA /OV SEA090010/TM 1320":                    "SEA UA /OV SEA090010/TM 1320",
	}
	for in, want := range cases {
		if got := stripWMOHeader(in); got != want {
			t.Errorf("stripWMOHeader(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTrendReportsRecoveringAndVariable(t *testing.T) {
	metars := mustMetars(t, `[
	 {"icaoId":"KSEA","obsTime":0,"fltCat":"VFR","clouds":[{"cover":"BKN","base":5000}]},
	 {"icaoId":"KSEA","obsTime":3600,"fltCat":"IFR","clouds":[{"cover":"OVC","base":700}]},
	 {"icaoId":"KSEA","obsTime":7200,"fltCat":"VFR","clouds":[{"cover":"BKN","base":4000}]}]`)
	res := buildTrend(metars, 3)
	if res.CategoryDirection != "variable" {
		t.Fatalf("category_direction = %s, want variable", res.CategoryDirection)
	}
	if res.CeilingDirection != "recovering" {
		t.Fatalf("ceiling_direction = %s, want recovering", res.CeilingDirection)
	}
}
