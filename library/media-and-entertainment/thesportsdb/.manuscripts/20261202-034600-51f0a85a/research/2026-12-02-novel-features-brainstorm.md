# Novel features brainstorm (subagent output, condensed audit trail)

## Customer model
- Dmitri, data-pipeline builder: joins other data sources to fixtures by team ID; free one-row search returns the wrong club; needs kickoff moves and postponements caught; checks settlement after games.
- Priya, fantasy/stats hobby developer: wants "what's on today" across followed leagues and scores next morning; eventsday caps at 3 rows; hits 429s looping leagues.
- Marcus, media-server user (Plex/Sportarr): wants next game, TV channel and highlights for his teams without three ID lookups.

## Candidates (pre-cut)
C1 resolve, C2 fixtures, C3 day, C4 moved, C5 settle, C6 form, C7 table, C8 h2h, C9 tv-next, C10 ics, C11 idmap, C12 unsettled, C13 catalog, C14 budget, C15 table-diff.

## Survivors
| # | Command | Score | Buildability |
|---|---------|-------|--------------|
| 1 | resolve | 9 | hand-code |
| 2 | fixtures | 9 | hand-code |
| 3 | settle | 8 | hand-code |
| 4 | day | 7 | hand-code |
| 5 | moved | 7 | hand-code |
| 6 | tv-next | 6 | hand-code |

## Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---------|-------------|---------------------------|
| form | Free eventslast too short; W/D/L fits in fixtures | fixtures |
| table | Thin rename of lookuptable, 5 rows free | fixtures |
| h2h | Needs many seasons synced, hundreds of calls | fixtures |
| ics | One-time setup, not weekly | tv-next |
| idmap | Same as resolve --csv | resolve |
| unsettled | Local subset of settle --overdue | settle |
| catalog | Re-shaped generated list endpoints | resolve |
| budget | Pacing belongs in the client | settle |
| table-diff | 5-row free cap makes diff empty | moved |
