# TheSportsDB CLI Brief

## API Identity
- Domain: open, crowd-edited sports database: leagues, teams, players, events (fixtures and results), venues, league tables, TV listings, YouTube highlights.
- Users: hobby developers, media-server users (Kodi, Plex, Jellyfin, Sportarr), fantasy and betting tooling that needs fixtures, results and IDs.
- Data profile: read-only REST JSON. v1 = `https://www.thesportsdb.com/api/v1/json/{key}/<method>.php` with key in the path; free shared key `123`. v2 = `https://www.thesportsdb.com/api/v2/json/...`, premium only, key in `X-API-KEY` header.
- Homepage: https://www.thesportsdb.com (docs at /documentation, which links official specs /api/spec/v1/openapi.yaml and /api/spec/v2/openapi.yaml).
- Data sources: none (single service).

## Reachability Risk
- Low. Probed 2026-12-02 with key 123: searchteams, eventsnextleague, lookuptable, eventsday, all_sports, search_all_leagues all HTTP 200. v2 without key returns HTTP 400.
- Tier hints: free tier caps rows per call (searchteams 1, lookuptable 5, eventsday 3, all_leagues 10). Rate limit 30 req/min free, 100 premium; HTTP 429 then wait one minute.
- Probe-safe endpoint: GET /searchteams.php?t=Arsenal (spec server description names it the quickstart).

## Top Workflows
1. Find an ID: search team / player / venue / event by name, then look it up by ID.
2. Fixtures: next and last events for a team or league; all events on a date (filter sport or league); full season schedule.
3. Results and detail: event lookup, results, lineup, timeline, stats, TV channels.
4. League context: table for a league and season, seasons list, teams in a league, players in a team.
5. Catalogue: all sports, countries, leagues; leagues by country and sport.

## Table Stakes
- Every v1 method as a command (35 operations in the official spec).
- `--json` output for scripts and agents; table output for people.
- Premium key from env var (`THESPORTSDB_API_KEY`) substituted for `123`; free key works with no setup.
- Clear handling of HTTP 429 (back off one minute) and of the API's `null` arrays for "no results".

## Data Layer
- Primary entities: leagues, teams, players, events, venues.
- Sync cursor: none from API; sync by league (teams, season events) keyed by idLeague + season.
- FTS/search: local search over synced team, player, league and event names. This matters because free-tier search returns only one row.

## Product Thesis
- Name: thesportsdb-pp-cli
- Why it should exist: no CLI exists (only libraries and MCP servers). The free tier is strict on rows and rate, so a local cache plus a rate-limit-aware client makes the free key far more useful. Agents get a stable JSON surface for "what is this team's ID", "when is the next match", "what was the score".

## Build Priorities
1. All v1 endpoints from the official spec, free key default, premium key via env.
2. Rate-limit-aware client (30/min free) with 429 retry after a wait.
3. Local SQLite cache + offline name search for teams, leagues, players and events.
4. Composite commands: `fixtures` (team or league, next/last in one view), `table`, `day` (events on a date across sports).
5. v2 premium endpoints (livescore) only if a premium key is set; v1 stays primary.
