// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"testing"
	"time"
)

func TestResolveRailStation(t *testing.T) {
	stations := []railStation{
		{Name: "Helsinki asema", ShortCode: "HKI", PassengerTraffic: true},
		{Name: "Helsinki Kivihaka", ShortCode: "KHK", PassengerTraffic: false},
		{Name: "Tampere asema", ShortCode: "TPE", PassengerTraffic: true},
		{Name: "Tampere tavara", ShortCode: "TPET", PassengerTraffic: false},
		{Name: "Kerava asema", ShortCode: "KE", PassengerTraffic: true},
	}
	cases := []struct {
		in, want string
		wantErr  bool
	}{
		{"HKI", "HKI", false},
		{"hki", "HKI", false},
		{"Helsinki", "HKI", false},
		{"tampere", "TPE", false},
		{"Tampere asema", "TPE", false},
		{"kera", "KE", false},
		{"", "", true},
		{"Nowhere", "", true},
	}
	for _, c := range cases {
		got, err := resolveRailStation(stations, c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("resolveRailStation(%q) expected error, got %+v", c.in, got)
			}
			continue
		}
		if err != nil || got.ShortCode != c.want {
			t.Errorf("resolveRailStation(%q) = %q, %v; want %q", c.in, got.ShortCode, err, c.want)
		}
	}
}

func TestRowDelay(t *testing.T) {
	five := 5
	cases := []struct {
		name string
		row  ttRow
		want *int
	}{
		{"api difference wins", ttRow{DifferenceInMinutes: &five, ScheduledTime: "2026-12-05T10:00:00.000Z", ActualTime: "2026-12-05T10:30:00.000Z"}, &five},
		{"computed from estimate", ttRow{ScheduledTime: "2026-12-05T10:00:00.000Z", LiveEstimateTime: "2026-12-05T10:07:30.000Z"}, intPtr(8)},
		{"actual beats estimate", ttRow{ScheduledTime: "2026-12-05T10:00:00.000Z", ActualTime: "2026-12-05T09:59:00.000Z", LiveEstimateTime: "2026-12-05T10:20:00.000Z"}, intPtr(-1)},
		{"no live data", ttRow{ScheduledTime: "2026-12-05T10:00:00.000Z"}, nil},
	}
	for _, c := range cases {
		got := rowDelay(c.row)
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("%s: rowDelay = %v, want %v", c.name, deref(got), deref(c.want))
		}
	}
}

func TestParseLatLon(t *testing.T) {
	if lat, lon, ok := parseLatLon("60.17, 24.94"); !ok || lat != 60.17 || lon != 24.94 {
		t.Fatalf("parseLatLon valid = %v %v %v", lat, lon, ok)
	}
	for _, bad := range []string{"Helsinki", "60.17", "95,20", "60,200", "a,b"} {
		if _, _, ok := parseLatLon(bad); ok {
			t.Errorf("parseLatLon(%q) should fail", bad)
		}
	}
}

func TestMinDistanceKm(t *testing.T) {
	// Helsinki to Tampere is roughly 160 km.
	point := json.RawMessage(`[23.7610, 61.4978]`)
	d, ok := minDistanceKm(point, 60.1699, 24.9384)
	if !ok || d < 150 || d > 170 {
		t.Fatalf("point distance = %v %v, want ~160km", d, ok)
	}
	multi := json.RawMessage(`[[[23.7610, 61.4978],[24.9384, 60.1699]]]`)
	if d, ok := minDistanceKm(multi, 60.1699, 24.9384); !ok || d > 0.01 {
		t.Fatalf("nested distance = %v %v, want ~0", d, ok)
	}
	if _, ok := minDistanceKm(json.RawMessage(`null`), 60, 24); ok {
		t.Fatal("null geometry should report ok=false")
	}
}

func TestDecodeAISETA(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	// 797810 = month 12, day 5, 17:50.
	if got := decodeAISETA(797810, now); got != "2026-12-05T17:50:00Z" {
		t.Fatalf("decodeAISETA = %q", got)
	}
	// January ETA seen in December rolls into next year.
	jan := int64(1<<16 | 3<<11 | 8<<6 | 15)
	if got := decodeAISETA(jan, now); got != "2027-01-03T08:15:00Z" {
		t.Fatalf("decodeAISETA rollover = %q", got)
	}
	// Month 0 means not available.
	if got := decodeAISETA(0, now); got != "" {
		t.Fatalf("decodeAISETA(0) = %q, want empty", got)
	}
}

func TestMatchVessels(t *testing.T) {
	all := []aisVesselMeta{
		{MMSI: 1, IMO: 9606900, Name: "VIKING GRACE"},
		{MMSI: 2, IMO: 1234567, Name: "GRACE"},
		{MMSI: 3, Name: "AMORELLA"},
	}
	if got := matchVessels(all, "grace"); len(got) != 2 || got[0].MMSI != 2 {
		t.Fatalf("exact name should rank first: %+v", got)
	}
	if got := matchVessels(all, "IMO 9606900"); len(got) != 1 || got[0].MMSI != 1 {
		t.Fatalf("IMO lookup: %+v", got)
	}
	if got := matchVessels(all, "titanic"); len(got) != 0 {
		t.Fatalf("no match expected: %+v", got)
	}
}

func TestSummarizeComposition(t *testing.T) {
	var comp compositionResp
	raw := `{"journeySections":[{"totalLength":100,"maximumSpeed":160,"locomotives":[{"locomotiveType":"Sr2"}],"wagons":[{"wagonType":"Ed"},{"wagonType":"Edfs","catering":true,"disabled":true}]}]}`
	if err := json.Unmarshal([]byte(raw), &comp); err != nil {
		t.Fatal(err)
	}
	got := summarizeComposition(comp)
	if got == nil || got.Cars != 2 || got.LengthM != 100 || len(got.Locomotives) != 1 {
		t.Fatalf("summary = %+v", got)
	}
	if len(got.Services) != 2 || got.Services[0] != "restaurant" || got.Services[1] != "accessible" {
		t.Fatalf("services = %v", got.Services)
	}
	if summarizeComposition(compositionResp{}) != nil {
		t.Fatal("empty composition should be nil")
	}
}

func intPtr(i int) *int { return &i }

func deref(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestDecodeAISETAImpossibleDate(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	nov31 := int64(11<<16 | 31<<11 | 8<<6 | 0)
	if got := decodeAISETA(nov31, now); got != "" {
		t.Fatalf("31 November should be rejected, got %q", got)
	}
}

func TestFindUpcomingRowRingTrain(t *testing.T) {
	tr := railTrain{TimeTableRows: []ttRow{
		{StationShortCode: "PSL", Type: "DEPARTURE", TrainStopping: true, ScheduledTime: "2026-12-05T10:00:00.000Z", ActualTime: "2026-12-05T10:00:30.000Z"},
		{StationShortCode: "PSL", Type: "DEPARTURE", TrainStopping: true, ScheduledTime: "2026-12-05T11:00:00.000Z"},
	}}
	r, ok := findUpcomingRow(tr, "PSL", "DEPARTURE")
	if !ok || r.ScheduledTime != "2026-12-05T11:00:00.000Z" {
		t.Fatalf("want second (upcoming) call, got %+v %v", r, ok)
	}
	if r, _ := findRow(tr, "PSL", "DEPARTURE"); r.ActualTime == "" {
		t.Fatal("findRow should keep returning the first call")
	}
}

func TestFlattenCoords(t *testing.T) {
	got := flattenCoords(json.RawMessage(`[[[24.9,60.1],[23.7,61.4]],[[25.0,60.2]]]`))
	if len(got) != 3 || got[2] != [2]float64{25.0, 60.2} {
		t.Fatalf("flattenCoords = %v", got)
	}
}

func TestMinDistanceKmGeoObject(t *testing.T) {
	obj := json.RawMessage(`{"type":"Point","coordinates":[24.9384,60.1699]}`)
	if d, ok := minDistanceKm(obj, 60.1699, 24.9384); !ok || d > 0.01 {
		t.Fatalf("geometry object distance = %v %v", d, ok)
	}
	if got := flattenCoords(json.RawMessage(`{"geometry":{"coordinates":[[1,2],[3,4]]}}`)); len(got) != 2 {
		t.Fatalf("flattenCoords feature object = %v", got)
	}
}
