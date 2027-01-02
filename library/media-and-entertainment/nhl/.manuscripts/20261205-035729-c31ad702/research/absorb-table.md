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
