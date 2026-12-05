# OpenDota CLI Brief

## API Identity
- Domain: Dota 2 match, player, hero, pro-scene and league statistics (OpenDota, open source, community run).
- Users: Dota 2 players checking their own stats, analysts and casters prepping pro matches, bot/agent builders, data hobbyists.
- Data profile: Keyless, read-only JSON over HTTPS at https://api.opendota.com/api. OpenAPI 3.0.3 spec (v31.1.1) published at the base URL. 55 paths. Optional api_key (query/Bearer) only raises limits; free tier is 60 req/min and 2000 req/day.
- Homepage: https://www.opendota.com (docs https://docs.opendota.com, spec served at https://api.opendota.com/api)
- Data sources: none (single-service CLI)

## Reachability Risk
- Low. Live probe 2026-12-05: /heroes, /heroStats, /proMatches, /search, /players/{id}, /players/{id}/wl, /leagues, /teams all 200 without a key. Main risk is the 2000/day free cap: the client must throttle (1 req/s) and dogfood must stay small.
- Probe-safe endpoint used: GET /heroes

## Top Workflows
1. Look up a player (search by name -> account_id -> profile, W/L, recent matches, most-played heroes).
2. Inspect a match in detail (match by id: players, heroes, KDA, items, duration, winner).
3. Hero meta: hero list and hero stats (pick/win rates by bracket, pro picks/bans), hero matchups.
4. Pro scene: recent pro matches, leagues and league matches, teams and team rosters/heroes.
5. Recent public matches feed for sampling.

## Table Stakes
- Every read endpoint from the spec (pyopendota covers most calls with a fire CLI; opendota.js covers 54 endpoints as a library).
- Rate limiting and local caching (pyopendota does both).
- JSON output for scripting.

## Data Layer
- Primary entities: heroes (id), hero_stats (id), pro_matches (match_id), leagues (leagueid), teams (team_id), pro_players (account_id).
- Sync cursor: none needed; small reference tables are full-sync snapshots. proMatches paginates by less_than_match_id.
- FTS/search: hero names, team names/tags, league names, pro player names searchable offline.
- Never cache /live, /publicMatches, /health (live data).

## Product Thesis
- Name: opendota-pp-cli
- Why it should exist: no maintained Go/agent-native CLI exists; pyopendota is a thin python-fire wrapper. A single binary with built-in 1 req/s throttle, offline hero/team/league lookup by name (so users never need to remember numeric IDs), and compact agent-friendly output fits Dota stats work in terminals and agents.

## Build Priorities
1. Spec-faithful read commands for players, matches, heroes, hero stats, pro matches/players, leagues, teams, search, public matches, records, rankings, benchmarks, distributions, constants.
2. Client-side throttle to 1 req/s with 429 backoff.
3. Local store of heroes/teams/leagues/pro players so names resolve offline.
4. Novel: player summary (profile + wl + top heroes + recent matches in one call), hero name resolution.

## Scope cuts
- Dropped: POST /request/{match_id} (queues parse jobs server side), POST /players/{account_id}/refresh (mutates server queue), GET /request/{jobId} (only meaningful after the dropped POST), /explorer (raw SQL against their DB, heavy, abuse-prone), api_key auth (not needed; keys out of scope).

## Competitors
- pyopendota (python, fire CLI, rate limit + file cache): https://github.com/hrishikeshrt/pyopendota
- opendota.js (npm library, no CLI)
- python-odota (library, unmaintained)
- STRATZ (GraphQL, requires key) is the commercial alternative.

## Reachability Gate
- Decision: PASS
- Evidence: GET https://api.opendota.com/api/heroes -> 200 (no key) at 2026-12-05T11:25:23Z
