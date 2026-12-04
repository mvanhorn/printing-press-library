# TheSportsDB CLI Absorb Manifest

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Search teams by name | TralahM/thesportsdb (Python), thesportsdb-mcp | (generated endpoint) searchteams get | --json/--select, cached, works with free key |
| 2 | Search players / venues / events / filename | TralahM/thesportsdb, nkl-kst/the-sports-db | (generated endpoint) searchplayers, searchvenues, searchevents get | Agent JSON, local cache |
| 3 | Lookup league / team / player / event / venue by ID | all wrappers | (generated endpoint) lookupleague, lookupteam, lookupplayer, lookupevent, lookupvenue get | Cached in SQLite |
| 4 | League table | TralahM/thesportsdb | (generated endpoint) lookuptable get | Season flag, table output |
| 5 | Player honours, former teams, milestones, contracts, results, stats | nkl-kst/the-sports-db | (generated endpoint) lookuphonours ... lookupplayerstats get | One CLI for all |
| 6 | Event results, lineup, timeline, stats, TV | @apicity/thesportsdb | (generated endpoint) eventresults, lookuplineup, lookuptimeline, lookupeventstats, lookuptv get | JSON + select |
| 7 | Team equipment (kits) | nkl-kst/the-sports-db | (generated endpoint) lookupequipment get | — |
| 8 | All sports / countries / leagues; leagues by country+sport | all wrappers | (generated endpoint) all_sports, all_countries, all_leagues, search_all_leagues get | Synced to local store |
| 9 | Seasons of a league, teams of a league, players of a team | all wrappers | (generated endpoint) search_all_seasons, search_all_teams, lookup_all_players get | Synced to local store |
| 10 | Next/last events for team and league | thesportsdb-mcp, TralahM | (generated endpoint) eventsnext, eventslast, eventsnextleague, eventspastleague get | — |
| 11 | Events on a day (sport/league filter), season schedule | TralahM, Sportarr | (generated endpoint) eventsday, eventsseason get | — |
| 12 | TV schedule and YouTube highlights | @apicity/thesportsdb | (generated endpoint) eventstv, eventshighlights get | — |
| 13 | Premium key support | all wrappers | (behavior in thesportsdb-pp-cli doctor) THESPORTSDB_API_KEY replaces the free key 123 in the URL path | Never printed |
| 14 | Offline name search | none (new) | thesportsdb-pp-cli search | Beats the free-tier 1-row search cap |
| 15 | Sync leagues/teams/events to SQLite | none (new) | thesportsdb-pp-cli sync | Rate-limit aware (30/min free) |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Score | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|-------|------------------------|------------------|
| 1 | Team ID resolver | thesportsdb-pp-cli resolve | hand-code | 9 | Free searchteams returns 1 row (can be the wrong club); local ranking over synced teams with alternate/short names, batch stdin, match reason | Use this command to map team names to TheSportsDB team IDs, in bulk or with sport and country filters. Do NOT use this command for free-text browsing of synced records; use 'search' instead. |
| 2 | Fixtures view | thesportsdb-pp-cli fixtures | hand-code | 9 | Merges next+last for a team or league, UTC and local kickoff, status, score, W/D/L | Use this command for one team's or one league's upcoming and recent games. Do NOT use this command for all games on a date across leagues; use 'day' instead. Do NOT use it to see what changed since the last sync; use 'moved' instead. |
| 3 | Settlement check | thesportsdb-pp-cli settle | hand-code | 8 | Picks overdue synced events, paced lookupevent batch, sorts into final / no score / postponed / cancelled / abandoned | Use this command to check whether finished games have trustworthy final results. Do NOT use this command to browse a team's recent results; use 'fixtures' instead. |
| 4 | Day slate | thesportsdb-pp-cli day | hand-code | 7 | Synced season events give the full slate; free eventsday caps at 3 and is flagged truncated | Use this command for all games on a date across several leagues. Do NOT use this command for one team's run of games; use 'fixtures' instead. |
| 5 | Kickoff and status changes | thesportsdb-pp-cli moved | hand-code | 7 | API has no change feed; compares live fixtures with stored snapshot to find reschedules and postponements | Use this command to find fixtures whose kickoff or status changed since the last sync. Do NOT use this command to list upcoming games; use 'fixtures' instead. |
| 6 | Next TV and highlights | thesportsdb-pp-cli tv-next | hand-code | 6 | Joins team -> next event -> TV channels and last event -> highlights | none |
