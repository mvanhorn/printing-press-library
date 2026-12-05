// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// agentRows decodes compact JSON output, unwrapping any results/data envelope.
func agentRows(t *testing.T, raw []byte) []map[string]any {
	t.Helper()
	var rows []map[string]any
	if json.Unmarshal(raw, &rows) == nil {
		return rows
	}
	var env map[string]any
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decode output: %v\n%s", err, raw)
	}
	for _, k := range []string{"results", "data"} {
		if v, ok := env[k]; ok {
			b, _ := json.Marshal(v)
			if json.Unmarshal(b, &rows) == nil {
				return rows
			}
			return agentRows(t, b)
		}
	}
	t.Fatalf("no row array in output: %s", raw)
	return nil
}

// A board with ten trains where only one has a live estimate and track must
// keep those fields under compact agent output.
func TestBoardAgentKeepsSparseEstimateAndTrack(t *testing.T) {
	delay := 4
	rows := make([]boardRow, 10)
	for i := range rows {
		rows[i] = boardRow{Station: "HKI", Train: "IC 1", TrainNumber: i + 1, Category: "Long-distance", Operator: "vr", Origin: "Helsinki", Destination: "Tampere", Scheduled: "2026-12-05T10:00:00Z"}
	}
	rows[3].Estimate = "2026-12-05T10:04:00Z"
	rows[3].DelayMinutes = &delay
	rows[3].Track = "7"

	flags := &rootFlags{asJSON: true, compact: true}

	var bare bytes.Buffer
	if err := printJSONFiltered(&bare, rows, flags); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(bare.String(), `"estimate"`) {
		t.Skip("compaction no longer drops sparse keys; keep list is redundant")
	}

	var out bytes.Buffer
	if err := printJSONFilteredKeep(&out, rows, flags, boardKeepFields...); err != nil {
		t.Fatal(err)
	}
	got := agentRows(t, out.Bytes())
	if len(got) != 10 {
		t.Fatalf("got %d rows, want 10", len(got))
	}
	if got[3]["estimate"] != "2026-12-05T10:04:00Z" || got[3]["track"] != "7" {
		t.Fatalf("sparse estimate/track dropped: %#v", got[3])
	}
	if got[3]["delay_minutes"] != float64(4) {
		t.Fatalf("delay dropped: %#v", got[3])
	}
}

// Nested rows (disruptions items) keep their sparse fields too.
func TestDisruptionsAgentKeepsSparseState(t *testing.T) {
	d := 1.0
	view := disruptionsView{Items: make([]disruptionItem, 10)}
	for i := range view.Items {
		view.Items[i] = disruptionItem{Mode: "road", Type: "roadwork", ID: "x", Title: "work", DistanceKm: &d}
	}
	view.Items[0].State = "SENT"
	view.Items[0].Stations = []string{"TPE"}
	var out bytes.Buffer
	if err := printJSONFilteredKeep(&out, view, &rootFlags{asJSON: true, compact: true}, disruptionKeepFields...); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v\n%s", err, out.String())
	}
	if len(got.Items) != 10 || got.Items[0]["state"] != "SENT" || got.Items[0]["stations"] == nil {
		t.Fatalf("sparse state/stations dropped: %s", out.String())
	}
}

func TestRailNoticeActive(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	past := "2026-12-01T00:00:00Z"
	future := "2026-12-10T00:00:00Z"
	cases := []struct {
		name string
		n    railNotice
		want bool
	}{
		{"published in window", railNotice{State: "SENT", StartDate: past, EndDate: future}, true},
		{"active trackwork open end", railNotice{State: "ACTIVE", StartDate: past}, true},
		{"draft", railNotice{State: "DRAFT", StartDate: past, EndDate: future}, false},
		{"removed", railNotice{State: "REMOVED", StartDate: past, EndDate: future}, false},
		{"rejected", railNotice{State: "REJECTED", StartDate: past}, false},
		{"finished", railNotice{State: "FINISHED", StartDate: past}, false},
		{"passive", railNotice{State: "PASSIVE", StartDate: past}, false},
		{"starts tomorrow", railNotice{State: "SENT", StartDate: future}, false},
		{"ended, state lagging", railNotice{State: "SENT", StartDate: past, EndDate: "2026-12-04T00:00:00Z"}, false},
	}
	for _, c := range cases {
		if got := railNoticeActive(c.n, now); got != c.want {
			t.Errorf("%s: railNoticeActive = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestInActiveWindow(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	if !inActiveWindow("", "", now) {
		t.Error("open window should be active")
	}
	if inActiveWindow("2026-12-06T00:00:00Z", "", now) {
		t.Error("planned roadwork should not be active")
	}
	if inActiveWindow("", "2026-12-05T11:00:00Z", now) {
		t.Error("ended incident should not be active")
	}
	if !inActiveWindow("2026-12-05T11:00:00Z", "2026-12-05T13:00:00Z", now) {
		t.Error("current incident should be active")
	}
}
