// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package client

import "testing"

func TestIsLiveDataPath(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/score/now", true},
		{"/score/2026-12-04", true},
		{"/scoreboard/now", true},
		{"/gamecenter/2026020460/boxscore", true},
		{"/wsc/game-story/2026020460", true},
		{"/schedule/now", true},
		{"/club-schedule-season/TOR/now", true},
		{"/club-schedule/TOR/week/now", true},
		{"/standings/now", true},
		{"https://api-web.nhle.com/v1/score/now", true},
		{"/standings/2026-12-01", true},
		{"/player/8478402/landing", true},
		{"/player/8478402/game-log/now", true},
		{"/club-stats/TOR/now", true},
		{"/skater-stats-leaders/current", true},
		{"/goalie-stats-leaders/current", true},
		{"/playoff-bracket/2026", true},
		{"/playoff-series/carousel/20252026", true},
		{"/standings-season", false},
		{"/roster/TOR/current", false},
		{"https://api.nhle.com/stats/rest/en/team", false},
		{"https://search.d3.nhle.com/api/v1/search/player", false},
	}
	for _, tc := range cases {
		if got := isLiveDataPath(tc.path); got != tc.want {
			t.Errorf("isLiveDataPath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}
