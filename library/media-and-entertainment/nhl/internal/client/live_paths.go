// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written (PATCH nhl-live-no-cache): NHL paths whose bodies change during
// games. The generated 5-minute response cache must not serve them.

package client

import (
	"net/url"
	"strings"
)

var liveDataPathPrefixes = []string{
	"/score/",
	"/scoreboard/",
	"/gamecenter/",
	"/wsc/game-story/",
	"/schedule/",
	"/club-schedule/",
	"/club-schedule-season/",
	"/standings/",
	"/player/",
	"/club-stats/",
	"/skater-stats-leaders/",
	"/goalie-stats-leaders/",
	"/playoff-bracket/",
	"/playoff-series/",
}

// isLiveDataPath reports whether a request path (relative or absolute URL)
// returns live game data that must bypass the response cache.
func isLiveDataPath(path string) bool {
	p := path
	if strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://") {
		u, err := url.Parse(p)
		if err != nil {
			return false
		}
		p = u.Path
		// Absolute api-web URLs carry the /v1 prefix.
		p = strings.TrimPrefix(p, "/v1")
	}
	if i := strings.IndexByte(p, '?'); i >= 0 {
		p = p[:i]
	}
	for _, pre := range liveDataPathPrefixes {
		if strings.HasPrefix(p, pre) || p+"/" == pre {
			return true
		}
	}
	return false
}
