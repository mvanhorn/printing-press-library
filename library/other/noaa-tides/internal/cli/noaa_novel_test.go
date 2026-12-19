// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"testing"
)

func TestComputeThresholdWindowsBelow(t *testing.T) {
	rows := []noaaRow{
		{T: "2025-01-01 00:00", V: "1.0"},
		{T: "2025-01-01 00:06", V: "-1.0"},
		{T: "2025-01-01 00:12", V: "-2.0"},
		{T: "2025-01-01 00:18", V: "1.0"},
		{T: "2025-01-01 00:24", V: "2.0"},
	}
	w := computeThresholdWindows(rows, 0, true)
	if len(w) != 1 {
		t.Fatalf("want 1 window, got %d", len(w))
	}
	if w[0].Start != "2025-01-01 00:03" || w[0].End != "2025-01-01 00:16" || w[0].Extreme != -2.0 {
		t.Fatalf("unexpected window %+v", w[0])
	}
	if got := computeThresholdWindows(rows, -5, true); len(got) != 0 {
		t.Fatalf("threshold never crossed must return no windows, got %+v", got)
	}
	open := computeThresholdWindows(rows, 1.5, false)
	if len(open) != 1 || !open[0].OpenEnd {
		t.Fatalf("above window at series end must be open-ended: %+v", open)
	}
}

func TestComputeSlackWindows(t *testing.T) {
	vals := []float64{2.0, 1.0, 0.2, -0.3, -1.0, -2.0, -1.0}
	times := []string{"2025-01-01 00:00", "2025-01-01 00:06", "2025-01-01 00:12", "2025-01-01 00:18", "2025-01-01 00:24", "2025-01-01 00:30", "2025-01-01 00:36"}
	var rows []currentRow
	for i, v := range vals {
		rows = append(rows, currentRow{Time: times[i], velocityValue: v})
	}
	w := computeSlackWindows(rows, 0.5)
	if len(w) != 1 {
		t.Fatalf("want 1 slack window, got %+v", w)
	}
	if w[0].Next != "ebb" || w[0].NextPeak != -2.0 || w[0].NextPeakAt != "2025-01-01 00:30" {
		t.Fatalf("unexpected next phase %+v", w[0])
	}
}

func TestJoinSurgeAndFloodHighs(t *testing.T) {
	obs := []noaaRow{{T: "a", V: "5.0"}, {T: "b", V: "6.0"}, {T: "c", V: ""}}
	pred := []noaaRow{{T: "a", V: "4.5"}, {T: "b", V: "5.0"}}
	pts, sum := joinSurge(obs, pred)
	if len(pts) != 2 || sum.MaxResidual != 1.0 || sum.MaxResidualAt != "b" || sum.MinResidual != 0.5 {
		t.Fatalf("unexpected surge %+v %+v", pts, sum)
	}
	th := []floodThreshold{{Name: "nws_minor", Value: 10}, {Name: "nws_major", Value: 12}}
	highs := classifyHighs([]noaaRow{{T: "1", V: "12.5", Type: "H"}, {T: "2", V: "9.5", Type: "H"}, {T: "3", V: "5", Type: "H"}, {T: "4", V: "11", Type: "L"}}, th, 1)
	if len(highs) != 2 || highs[0].Level != "nws_major" || highs[1].Level != "near" {
		t.Fatalf("unexpected highs %+v", highs)
	}
}

func TestNearestStationsAndIDs(t *testing.T) {
	rows := []catalogStation{{ID: "far", Lat: 0, Lng: 0}, {ID: "near", Lat: 37.8, Lng: -122.46}}
	got := nearestStations(rows, 37.81, -122.47, 1)
	if len(got) != 1 || got[0].ID != "near" {
		t.Fatalf("unexpected nearest %+v", got)
	}
	for _, bad := range []string{"", "a/b", "../x", "9414290?x=1"} {
		if checkStationID(bad) == nil {
			t.Fatalf("expected %q to be rejected", bad)
		}
	}
	if checkStationID("SFB1201") != nil || checkStationID("ACT0091_1") != nil {
		t.Fatal("valid ids rejected")
	}
}
