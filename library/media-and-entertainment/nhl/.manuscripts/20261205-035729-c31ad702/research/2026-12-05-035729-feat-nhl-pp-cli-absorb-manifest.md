# NHL CLI Absorb Manifest

Accepted under overnight batch authorization (2026-12-05), lane policy rev 2: agent decision, recommended scope, read-only commands only, nothing keyed or paid. No stubs.

Sources: gitlab.com/dword4/nhlapi (community reference), github.com/Zmalski/NHL-API-Reference (community reference), nhl-api-py (PyPI wrapper, github.com/coreyjs/nhl-api-py). Every endpoint verified live with curl on 2026-12-05.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Standings now / on date | nhl-api-py standings | (generated endpoint) standings now / standings get | --json/--select, date arg |
| 2 | Standings season list | Zmalski reference | (generated endpoint) standings seasons | season metadata |
| 3 | League schedule now / date | nhl-api-py schedule | (generated endpoint) schedule now / schedule get | agent JSON |
| 4 | Schedule calendar | Zmalski reference | (generated endpoint) schedule calendar | |
| 5 | Scores now / date | nhl-api-py | (generated endpoint) scores now / scores get | short-TTL, never long-cached |
| 6 | Scoreboard | Zmalski reference | (generated endpoint) scoreboard now | |
| 7 | Team schedule week/month/season | nhl-api-py | (generated endpoint) club-schedule week / month / season | |
| 8 | Boxscore | nhl-api-py game_center | (generated endpoint) games boxscore | --select narrows huge payload |
| 9 | Play-by-play | nhl-api-py | (generated endpoint) games play-by-play | |
| 10 | Game landing (summary) | Zmalski reference | (generated endpoint) games landing | |
| 11 | Game story | Zmalski reference | (generated endpoint) games story | |
| 12 | Team roster current/season | nhl-api-py teams | (generated endpoint) roster current / roster season | |
| 13 | Roster seasons | Zmalski reference | (generated endpoint) roster seasons | |
| 14 | Team stats | Zmalski reference | (generated endpoint) club-stats now / season | |
| 15 | Prospects | Zmalski reference | (generated endpoint) roster prospects | |
| 16 | Player landing | nhl-api-py stats | (generated endpoint) players get | |
| 17 | Player game log | nhl-api-py | (generated endpoint) players game-log | |
| 18 | Player search | nhl-api-py misc | (generated endpoint) players search | |
| 19 | Player spotlight | Zmalski reference | (generated endpoint) players spotlight | |
| 20 | Skater leaders | nhl-api-py | (generated endpoint) leaders skaters | category/limit flags |
| 21 | Goalie leaders | nhl-api-py | (generated endpoint) leaders goalies | |
| 22 | Playoff bracket | Zmalski reference | (generated endpoint) playoffs bracket | |
| 23 | Playoff series carousel | Zmalski reference | (generated endpoint) playoffs carousel | |
| 24 | Draft rankings / picks | nhl-api-py draft | (generated endpoint) draft rankings / draft picks | |
| 25 | TV schedule | Zmalski reference | (generated endpoint) tv schedule | |
| 26 | Stats REST teams/franchises/seasons | dword4 nhlapi | (generated endpoint) stats teams / franchises / seasons | syncable reference tables |
| 27 | Skater/goalie/team summary with cayenneExp | nhl-api-py stats | (generated endpoint) stats skater-summary / goalie-summary / team-summary | --cayenne-exp, --sort, --limit |
| 28 | Glossary | dword4 nhlapi | (generated endpoint) stats glossary | |
Dropped after live probing (404): /v1/where-to-watch, /v1/seasons.

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Team next/last game | team next | hand-code | Joins season schedule with standings; no single endpoint returns next game plus recent results plus opponent record (8/10) | Use this command for one team's upcoming game and recent results. Do NOT use this command for the season series between two specific teams; use 'h2h' instead. |
| 2 | Wildcard and playoff race | standings race | hand-code | Points back of the last wildcard, games in hand, and 82-game pace are derived, not returned (8/10) | Use this command for playoff-race math (points back, games in hand, pace). Do NOT use it for the raw standings table; use 'standings now' instead. |
| 3 | Head-to-head season series | h2h | hand-code | Filters and aggregates a season schedule into a series record and remaining meetings (8/10) | Use this command for the season series between two named teams. Do NOT use it for a single team's next or last game; use 'team next' instead. |
| 4 | Player recent form | players form | hand-code | Aggregates last N game-log rows against season per-game rates (7/10) | Use this command for one player's last-N-games trend against his season average. Do NOT use it to compare two players; use 'players compare' instead. |
| 5 | Player comparison | players compare | hand-code | Resolves names via search and fans out to two player landings side by side (7/10) | Use this command to compare two players' season and career totals side by side. Do NOT use it for one player's recent-game trend; use 'players form' instead. |
| 6 | Fantasy schedule density | schedule density | hand-code | Counts games per team, light-night games, and back-to-backs across a 7-day game week (7/10) | none |

Killed: slate, games summary, team b2b, scores watch, goalies tonight, odds tonight, players streaks, standings trend, team leaders (see subagent audit in run notes).

Hand-code count: 6 of 6 novel features. Stubs: none.
