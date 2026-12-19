# Novel features brainstorm (subagent output, 2026-12-05)

## Customer model
- Dana, data journalist: spreadsheet of 50-300 addresses; geopy+RateLimiter script that re-geocodes everything after a crash; no signal for bad matches.
- Ravi, field researcher/photographer: GPS coordinates like 45.52,-122.68; wants neighborhood/city/country for captions; negative longitudes break naive CLIs; zoom guesswork.
- Mira, OSM mapper and self-hoster: checks /status freshness, looks up N/W/R ids, compares her instance to the public server by hand.
- AI agent: "where is X", "how far is X from Y", "what is at this coordinate"; risks generic UA and >1 rps bursts.

## Candidates (pre-cut)
C1 batch (keep), C2 distance (keep), C3 where (keep), C4 history (dup of framework search), C5 geojson (collides with export; fold into batch), C6 freshness (keep), C7 hierarchy (wrapper of details), C8 contains (5-6 requests per point; fold into where), C9 nearby (sparse local store), C10 ambiguous (fold into batch confidence), C11 verify (doubles requests), C12 osm-url (trivial), C13 bbox (no weekly use), C14 server-diff (keep).

## Survivors and kills
### Survivors
| # | Feature | Command | Score | Buildability | Persona |
|---|---|---|---|---|---|
| 1 | Resumable small-batch geocode | batch | 10/10 | hand-code | Dana, agent |
| 2 | Distance between places/coords | distance | 8/10 | hand-code | agent, Dana |
| 3 | Caption-ready place label | where | 8/10 | hand-code | Ravi, agent |
| 4 | Instance freshness check | freshness | 7/10 | hand-code | Mira |
| 5 | Cross-server diff | server-diff | 6/10 | hand-code | Mira |

### Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| history | Duplicates framework search | batch |
| geojson | Collides with export; folds into batch | batch |
| hierarchy | Thin wrapper of details | where |
| contains | 5-6 reverse calls per point under 1 rps | where |
| nearby | Sparse local store, no evidence | distance |
| ambiguous | geocode --limit plus commentary | batch |
| verify | Doubles request cost | batch |
| osm-url | Trivial formatting | server-diff |
| bbox | geocode already returns boundingbox; score < 5 | distance |
