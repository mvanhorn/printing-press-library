// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/mvanhorn/printing-press-library/library/travel/tfl/internal/store"
)

func TestParseLineStatusesKeepsWorst(t *testing.T) {
	data := json.RawMessage(`[
	 {"id":"northern","name":"Northern","modeName":"tube","lineStatuses":[
	   {"statusSeverity":9,"statusSeverityDescription":"Minor Delays","reason":"a"},
	   {"statusSeverity":6,"statusSeverityDescription":"Severe Delays","reason":"  signal   failure "}]},
	 {"id":"victoria","name":"Victoria","modeName":"tube","lineStatuses":[{"statusSeverity":10,"statusSeverityDescription":"Good Service"}]}]`)
	got, err := parseLineStatuses(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 rows, got %d", len(got))
	}
	if got[0].Severity != 6 || got[0].Status != "Severe Delays" || got[0].Reason != "signal failure" {
		t.Fatalf("northern row = %+v", got[0])
	}
	if got[1].Severity != goodServiceSeverity {
		t.Fatalf("victoria severity = %d", got[1].Severity)
	}
}

func TestNormalizeModes(t *testing.T) {
	cases := map[string]string{
		"":                 defaultRailModes,
		" Tube, DLR,tube ": "tube,dlr",
		"bus":              "bus",
	}
	for in, want := range cases {
		if got := normalizeModes(in); got != want {
			t.Errorf("normalizeModes(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLooksLikeStopID(t *testing.T) {
	cases := map[string]bool{"940GZZLUOXC": true, "HUBKGX": true, "490000129D": true, "oxford circus": false, "victoria": false}
	for in, want := range cases {
		if got := looksLikeStopID(in); got != want {
			t.Errorf("looksLikeStopID(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestParseLatLon(t *testing.T) {
	if lat, lon, ok := parseLatLon("51.5072,-0.1276"); !ok || lat != 51.5072 || lon != -0.1276 {
		t.Fatalf("got %v %v %v", lat, lon, ok)
	}
	for _, bad := range []string{"waterloo", "95,0", "51.5", "51.5,-200"} {
		if _, _, ok := parseLatLon(bad); ok {
			t.Errorf("parseLatLon(%q) accepted", bad)
		}
	}
}

func TestParseBikePointsFlattensCounts(t *testing.T) {
	data := json.RawMessage(`[{"id":"BikePoints_1","commonName":"River Street","lat":51.5,"lon":-0.1,"additionalProperties":[
	 {"key":"NbBikes","value":"3"},{"key":"NbEBikes","value":"1"},{"key":"NbStandardBikes","value":"2"},{"key":"NbEmptyDocks","value":"16"},{"key":"NbDocks","value":"19"},{"key":"Installed","value":"true"}]}]`)
	got, err := parseBikePoints(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Bikes != 3 || got[0].EBikes != 1 || got[0].StandardBikes != 2 || got[0].EmptyDocks != 16 || got[0].Docks != 19 {
		t.Fatalf("got %+v", got)
	}
}

func TestHaversineMeters(t *testing.T) {
	// Trafalgar Square to Waterloo station is roughly 1.1 km.
	d := haversineMeters(51.5080, -0.1281, 51.5031, -0.1132)
	if d < 1000 || d > 1250 {
		t.Fatalf("distance = %.0f", d)
	}
}

func TestDiffStatuses(t *testing.T) {
	prev := map[string]lineStatus{
		"northern": {LineID: "northern", Name: "Northern", Severity: 10, Status: "Good Service"},
		"central":  {LineID: "central", Name: "Central", Severity: 6, Status: "Severe Delays"},
	}
	cur := []lineStatus{
		{LineID: "northern", Name: "Northern", Severity: 9, Status: "Minor Delays"},
		{LineID: "central", Name: "Central", Severity: 6, Status: "Severe Delays"},
		{LineID: "jubilee", Name: "Jubilee", Severity: 9, Status: "Minor Delays"},
	}
	got := diffStatuses(prev, cur)
	if len(got) != 1 || got[0].LineID != "northern" || got[0].Direction != "worse" {
		t.Fatalf("got %+v", got)
	}
	if len(diffStatuses(map[string]lineStatus{}, cur)) != 0 {
		t.Fatal("no previous snapshot must yield no changes")
	}
}

func TestAggregateReliabilityEpisodes(t *testing.T) {
	s := func(sev int, at string) snapshotSample {
		st := "Good Service"
		if sev != 10 {
			st = "Minor Delays"
		}
		return snapshotSample{lineID: "district", name: "District", mode: "tube", status: st, fetchedAt: at, severity: sev}
	}
	rows := aggregateReliability([]snapshotSample{s(10, "1"), s(9, "2"), s(9, "3"), s(10, "4"), s(9, "5")})
	if len(rows) != 1 {
		t.Fatalf("rows = %d", len(rows))
	}
	r := rows[0]
	if r.Samples != 5 || r.Episodes != 2 || r.DisruptedShare != 0.6 || r.WorstSeverity != 9 {
		t.Fatalf("got %+v", r)
	}
	if len(aggregateReliability(nil)) != 0 {
		t.Fatal("empty input must give empty rows")
	}
}

func TestSnapshotRoundTrip(t *testing.T) {
	ctx := context.Background()
	st, err := store.OpenWithContext(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := store.EnsureTflStatusSnapshots(ctx, st.DB()); err != nil {
		t.Fatal(err)
	}
	t1 := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	t2 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	if err := saveSnapshot(ctx, st.DB(), t1, []lineStatus{{LineID: "central", Name: "Central", Mode: "tube", Severity: 10, Status: "Good Service"}}); err != nil {
		t.Fatal(err)
	}
	if err := saveSnapshot(ctx, st.DB(), t2, []lineStatus{{LineID: "central", Name: "Central", Mode: "tube", Severity: 6, Status: "Severe Delays"}}); err != nil {
		t.Fatal(err)
	}
	prev, err := loadPreviousSnapshots(ctx, st.DB(), []string{"central"})
	if err != nil {
		t.Fatal(err)
	}
	if prev.fetchedAt != t2 || prev.rows["central"].Severity != 6 {
		t.Fatalf("prev = %+v", prev)
	}
	samples, runs, err := loadSamples(ctx, st.DB(), time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), "tube")
	if err != nil || runs != 2 || len(samples) != 2 {
		t.Fatalf("samples=%d runs=%d err=%v", len(samples), runs, err)
	}
}

func TestSeverityRankHandlesCodesAboveTen(t *testing.T) {
	for code, want := range map[int]bool{10: false, 18: false, 19: false, 6: true, 11: true, 16: true, 20: true, 9: true} {
		if got := isDisruptedSeverity(code); got != want {
			t.Errorf("isDisruptedSeverity(%d) = %v, want %v", code, got, want)
		}
	}
	data := []byte(`[{"id":"x","name":"X","modeName":"tube","lineStatuses":[{"statusSeverity":10,"statusSeverityDescription":"Good Service"},{"statusSeverity":11,"statusSeverityDescription":"Part Closed"}]}]`)
	rows, err := parseLineStatuses(data)
	if err != nil || len(rows) != 1 || rows[0].Severity != 11 {
		t.Fatalf("want worst status Part Closed (11), got %+v err %v", rows, err)
	}
	ch := diffStatuses(map[string]lineStatus{"x": {LineID: "x", Severity: 10, Status: "Good Service"}}, []lineStatus{{LineID: "x", Severity: 16, Status: "Not Running"}})
	if len(ch) != 1 || ch[0].Direction != "worse" {
		t.Fatalf("10 -> 16 should be worse, got %+v", ch)
	}
}

func TestReliabilitySkipsServiceClosed(t *testing.T) {
	rows := aggregateReliability([]snapshotSample{
		{lineID: "a", name: "A", status: "Service Closed", severity: 20},
		{lineID: "a", name: "A", status: "Good Service", severity: 10},
	})
	if len(rows) != 1 || rows[0].Samples != 1 || rows[0].Episodes != 0 {
		t.Fatalf("overnight closure should not count, got %+v", rows)
	}
}
