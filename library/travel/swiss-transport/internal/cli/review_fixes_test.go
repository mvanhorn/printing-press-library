// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"strings"
	"testing"
)

func TestTransfersRiskUnknownWithoutTimes(t *testing.T) {
	conn := tConnection{Sections: []tSection{
		{Journey: &tJourney{Name: "IC 1"}},
		{Journey: &tJourney{Name: "S 2"}},
	}}
	tc := analyzeTransfers(conn, 4)
	if len(tc.Changes) != 1 || tc.Risk != "unknown" {
		t.Fatalf("risk = %q changes = %d, want unknown/1", tc.Risk, len(tc.Changes))
	}
	direct := analyzeTransfers(tConnection{Sections: []tSection{{Journey: &tJourney{Name: "IC 1"}}}}, 4)
	if direct.Risk != "none" {
		t.Fatalf("direct risk = %q, want none", direct.Risk)
	}
}

func TestTwoStationArgsRejectsUnquotedNames(t *testing.T) {
	if _, _, err := twoStationArgs([]string{"Zürich", "HB", "Bern"}); err == nil || !strings.Contains(err.Error(), "quote") {
		t.Fatalf("want quote hint, got %v", err)
	}
}

func TestDashOr(t *testing.T) {
	v := 0
	if dashOr(nil) != "-" || dashOr(&v) != "0" {
		t.Fatal("dashOr mismatch")
	}
}
