// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"testing"
	"time"
)

func TestBuildTrendZeroBasedMonth(t *testing.T) {
	// Points use Lichess's 0-based month: [2026, 10, 1] is 1 November 2026.
	h := ratingHistory{Name: "Blitz", Points: [][]int{{2026, 8, 1, 2900}, {2026, 10, 1, 3000}, {2026, 11, 1, 2950}}}
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	tr := buildTrend(h, now, []int{7, 90})
	if tr == nil || tr.Current != 2950 || tr.Peak != 3000 || tr.PeakOn != "2026-11-01" {
		t.Fatalf("unexpected trend %+v", tr)
	}
	// 7d cutoff is 2026-11-28: the last point on or before it is 2026-11-01 (3000).
	if tr.Changes[0].Delta == nil || *tr.Changes[0].Delta != -50 {
		t.Fatalf("7d delta should be -50, got %+v", tr.Changes[0])
	}
	// 90d cutoff is 2026-09-06: the last point on or before it is 2026-09-01 (2900).
	if tr.Changes[1].Delta == nil || *tr.Changes[1].Delta != 50 {
		t.Fatalf("90d delta should be 50, got %+v", tr.Changes[1])
	}
}

func TestGameResultAndSide(t *testing.T) {
	var g lichessGame
	g.Players.White.User.ID = "alice"
	g.Players.Black.User.ID = "bob"
	g.Winner = "black"
	g.Status = "resign"
	if g.side("Alice") != "white" || g.result("white") != "loss" || g.result("black") != "win" {
		t.Fatalf("side/result mismatch")
	}
	g.Winner, g.Status = "", "stalemate"
	if g.result("white") != "draw" {
		t.Fatalf("stalemate should be a draw")
	}
	g.Status = "aborted"
	if g.result("white") != "" {
		t.Fatalf("aborted should not count")
	}
}

func TestWDLScoreAndBand(t *testing.T) {
	w := &wdl{}
	for _, r := range []string{"win", "draw", "loss", "win", ""} {
		w.add(r)
	}
	if w.Games != 4 || w.ScorePct != 62.5 {
		t.Fatalf("unexpected tally %+v", w)
	}
	if ratingBand(2000, 2150) != "higher" || ratingBand(2000, 1850) != "lower" || ratingBand(2000, 2050) != "similar" {
		t.Fatalf("rating band mismatch")
	}
}
