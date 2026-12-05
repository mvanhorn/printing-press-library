// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"testing"
)

func TestWalkDurationAcceptsStringAndNumber(t *testing.T) {
	for _, raw := range []string{`{"walk":{"duration":"180"}}`, `{"walk":{"duration":180}}`} {
		var s tSection
		if err := json.Unmarshal([]byte(raw), &s); err != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}
		if s.Walk == nil || !s.Walk.Duration.Valid || s.Walk.Duration.Value != 180 {
			t.Fatalf("decode %s: got %+v", raw, s.Walk)
		}
	}
}

func TestIsRailIncludesSpecialTrains(t *testing.T) {
	code := func(n int) *tJourney { return &tJourney{CategoryCode: &n} }
	if !isRail(code(8)) || !isRail(code(0)) || isRail(code(4)) || isRail(code(6)) {
		t.Fatal("isRail category mapping wrong")
	}
}

func TestPickFormationStopNoBorrowing(t *testing.T) {
	stops := []fStop{{Station: tStation{ID: "1", Name: "A"}}, {Station: tStation{ID: "2", Name: "B"}}}
	if got := pickFormationStop(stops, "9", "Z"); got != nil {
		t.Fatalf("missing station should not match, got %+v", got.Station)
	}
	if got := pickFormationStop(stops, "", ""); got == nil || got.Station.ID != "1" {
		t.Fatal("trip mode should default to first stop")
	}
	if got := pickFormationStop(stops, "", "b"); got == nil || got.Station.ID != "2" {
		t.Fatal("name match failed")
	}
}
