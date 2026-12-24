// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestLocalQueryTranslatesAWCSelectors(t *testing.T) {
	q := parseLocalListQuery(map[string]string{"ids": "ksea", "format": "json"})
	if len(q.rowSelecting) != 0 || q.equality["icaoId"] != "KSEA" || len(q.equality) != 1 {
		t.Fatalf("single id: equality=%v rowSelecting=%v", q.equality, q.rowSelecting)
	}
	for _, params := range []map[string]string{
		{"ids": "KSEA,KPDX", "format": "json"},
		{"ids": "@WA"},
		{"bbox": "45,-123,46,-122", "format": "json"},
		{"ids": "KSEA", "hours": "3"},
	} {
		if q := parseLocalListQuery(params); len(q.rowSelecting) == 0 {
			t.Fatalf("%v must fail closed locally, got equality=%v", params, q.equality)
		}
	}
	rows := []json.RawMessage{json.RawMessage(`{"icaoId":"KSEA","fltCat":"VFR"}`), json.RawMessage(`{"icaoId":"KPDX","fltCat":"IFR"}`)}
	got, noted := applyLocalListFilters(rows, map[string]string{"ids": "KSEA", "format": "json"})
	if len(got) != 1 || !strings.Contains(string(got[0]), "KSEA") || len(noted) != 0 {
		t.Fatalf("local filter = %s noted=%v", got, noted)
	}
}

func TestPirepCorridorUsesCrossTrackDistance(t *testing.T) {
	// Route due east along 45N; samples are ~10 NM apart.
	samples := routeSamples([][2]float64{{45, -122}, {45, -121}}, 10)
	var reps []awcPirep
	// Both reports sit midway between two samples: one 0.5 NM off the route,
	// one 3 NM off. Distance to the nearest sample would be ~4.3 NM for both.
	raw := `[{"lat":45.00833,"lon":-121.5355,"obsTime":2,"rawOb":"near"},{"lat":45.05,"lon":-121.5355,"obsTime":1,"rawOb":"far"}]`
	if err := json.Unmarshal([]byte(raw), &reps); err != nil {
		t.Fatal(err)
	}
	got := filterPireps(reps, samples, 1)
	if len(got) != 1 || got[0].Raw != "near" || got[0].DistanceNM > 0.6 {
		t.Fatalf("corridor 1 NM = %+v", got)
	}
	if got := filterPireps(reps, samples, 3.5); len(got) != 2 {
		t.Fatalf("corridor 3.5 NM should include both, got %d", len(got))
	}
	// A point beyond the route end measures to the endpoint, not the line.
	if d := minDistanceToRouteNM(45, -120.9, samples); d < 4 {
		t.Fatalf("past-the-end distance = %v", d)
	}
}

func TestCrosswindUnknownAndVariableWind(t *testing.T) {
	ap := awcAirport{IcaoID: "KAAA", Runways: []awcRunway{{ID: "16/34", Dimension: "8000x150", Alignment: flexFloat{Value: 160, Valid: true}}}}
	missing := mustMetars(t, `[{"icaoId":"KAAA"}]`)[0]
	r := computeCrosswind(ap, missing, "", 10)
	if r.WindStatus != "missing" || r.BestRunway != "" || r.BestRunwayNote == "" {
		t.Fatalf("missing wind = %+v", r)
	}
	for _, rw := range r.Runways {
		if rw.HeadwindKt != nil || rw.CrosswindKt != nil || rw.ExceedsMax {
			t.Fatalf("missing wind must leave components null: %+v", rw)
		}
	}
	vrb := mustMetars(t, `[{"icaoId":"KAAA","wdir":"VRB","wspd":12,"wgst":20}]`)[0]
	r = computeCrosswind(ap, vrb, "", 15)
	if r.WindStatus != "variable" || r.BestRunway != "" {
		t.Fatalf("variable wind must not pick a runway: %+v", r)
	}
	for _, rw := range r.Runways {
		if rw.HeadwindKt != nil || rw.CrosswindKt == nil || *rw.CrosswindKt != 12 || !rw.ExceedsMax {
			t.Fatalf("variable wind components = %+v", rw)
		}
	}
	fixed := mustMetars(t, `[{"icaoId":"KAAA","wdir":170,"wspd":10}]`)[0]
	if r := computeCrosswind(ap, fixed, "", 0); r.WindStatus != "fixed" || r.BestRunway != "16" {
		t.Fatalf("fixed wind = %+v", r)
	}
}

func TestTafWorstCaseTracksEachElement(t *testing.T) {
	var taf awcTaf
	raw := `{"icaoId":"KAAA","fcsts":[
	 {"timeFrom":0,"timeTo":36000,"fcstChange":null,"wspd":10,"visib":"6+","clouds":[{"cover":"OVC","base":900}]},
	 {"timeFrom":3600,"timeTo":10800,"fcstChange":"TEMPO","wspd":25,"wgst":40,"visib":0.5,"clouds":[{"cover":"BKN","base":2000}]}]}`
	if err := json.Unmarshal([]byte(raw), &taf); err != nil {
		t.Fatal(err)
	}
	w := buildTafWindow(taf, time.Unix(0, 0), time.Unix(7200, 0)).WorstCase
	if w == nil || w.Category != "LIFR" || !strings.HasPrefix(w.CategoryFrom, "TEMPO") {
		t.Fatalf("category = %+v", w)
	}
	if w.CeilingFt == nil || *w.CeilingFt != 900 || !strings.HasPrefix(w.CeilingFrom, "BASE") {
		t.Fatalf("lowest ceiling must come from the base group: %+v", w)
	}
	if w.VisibilitySM == nil || *w.VisibilitySM != 0.5 || w.WindKt == nil || *w.WindKt != 25 || w.GustKt == nil || *w.GustKt != 40 {
		t.Fatalf("visibility/wind/gust extremes = %+v", w)
	}
	p := buildTafWindow(taf, time.Unix(0, 0), time.Unix(7200, 0)).Prevailing
	if p == nil || p.Category != "IFR" || p.GustKt != nil || *p.VisibilitySM != 6 {
		t.Fatalf("prevailing must ignore TEMPO: %+v", p)
	}
}

func TestTrendFogRiskMatchesHelp(t *testing.T) {
	steady := func(spread float64) []awcMetar {
		return mustMetars(t, `[{"icaoId":"KAAA","obsTime":3600,"temp":5,"dewp":`+jsonNum(5-spread)+`},{"icaoId":"KAAA","obsTime":0,"temp":5,"dewp":`+jsonNum(5-spread)+`}]`)
	}
	if !buildTrend(steady(1), 2).FogRisk {
		t.Fatalf("spread 1C should flag fog risk even when not closing")
	}
	if buildTrend(steady(2), 2).FogRisk {
		t.Fatalf("spread 2C that is not closing must not flag fog risk")
	}
	if !strings.Contains(newNovelTrendCmd(&rootFlags{}).Long, "1C or less, or 3C or less and closing") {
		t.Fatalf("help must describe the fog rule the code applies")
	}
}

func jsonNum(f float64) string {
	b, _ := json.Marshal(f)
	return string(b)
}

func TestNovelCommandsValidateBeforeDryRun(t *testing.T) {
	cases := [][]string{
		{"crosswind", "KSEA", "KPDX"},
		{"taf-window", "KSEA", "--from", "2026-12-05T20:00:00Z"},
		{"trend", "KSEA", "--hours", "0"},
		{"brief", "KSEA", "--corridor", "0"},
		{"categories", "@WA", "--at-or-below", "XYZ"},
		{"alternates", "KPDX", "--min", "XYZ"},
	}
	for _, args := range cases {
		root := RootCmd()
		root.SetArgs(append(args, "--dry-run", "--json"))
		var out strings.Builder
		root.SetOut(&out)
		root.SetErr(&out)
		err := root.Execute()
		if err == nil {
			t.Errorf("%v: invalid input must fail even under --dry-run; output %s", args, out.String())
			continue
		}
		if code := ExitCode(err); code != 2 {
			t.Errorf("%v: exit code = %d, want 2 (usage)", args, code)
		}
		var res struct {
			Success *bool  `json:"success"`
			DryRun  bool   `json:"dry_run"`
			Error   string `json:"error"`
		}
		line := strings.TrimSpace(out.String())
		if i := strings.Index(line, "{"); i >= 0 {
			line = line[i:]
		}
		if json.NewDecoder(strings.NewReader(line)).Decode(&res) != nil || res.Success == nil || *res.Success || !res.DryRun || res.Error == "" {
			t.Errorf("%v: want a success:false dry-run JSON result, got %q", args, out.String())
		}
	}
}
