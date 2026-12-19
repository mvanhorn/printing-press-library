# Lichess CLI Brief

## API Identity
- Domain: Lichess.org, the free/libre open-source chess server. Public read API at https://lichess.org/api/* (plus tablebase/explorer subdomains, out of scope).
- Users: chess players, coaches, streamers, tournament organizers, chess data hobbyists, and agents answering "how is X doing / what's on now" questions.
- Data profile: player profiles and per-variant ratings, rating history time series, game exports (JSON/NDJSON with PGN, clocks, openings), arena and swiss tournaments with standings, daily puzzle and puzzle by id, TV channels and current featured games, leaderboards, broadcasts, FIDE player ratings, teams, simuls, live streamers, head-to-head crosstables, cloud evals.
- Homepage: https://lichess.org (API reference https://lichess.org/api, OpenAPI at github.com/lichess-org/api doc/specs/lichess-api.yaml).
- Data sources: none (single-service CLI).

## Reachability Risk
- None. 34 keyless probes on 2026-12-05 returned 200 (profiles, rating-history, perf, activity, games export ndjson, tv, tournaments, broadcasts, fide, teams, simuls, streamers, crosstable, autocomplete, cloud-eval).
- Rate limit: docs say make one request at a time; on HTTP 429 wait a full minute before resuming. CLI must serialize and back off.
- Probe-safe endpoint used: GET /api/user/{username} (and /api/version).

## Top Workflows
1. Scout a player: profile + per-perf ratings + rating history trend + recent activity (`user get`, `user rating-history`, `user perf`).
2. Export and analyze a player's recent games (NDJSON stream with `max`, `perfType`, `since/until`, `opening`), then summarize results by opening/color/opponent rating.
3. What's on now: TV channels, featured game per channel, live streamers, current tournaments, top broadcasts.
4. Leaderboards: top N per perf type, top-10 overview.
5. Tournaments: list current/upcoming arenas, get one, standings/results, games; swiss info and results; a player's played/created tournaments.
6. Puzzles: daily puzzle and puzzle by id; a user's storm dashboard.

## Table Stakes
- berserk (official Python client, lichess-org/berserk): users, games export, tournaments, puzzles, tv.
- karayaman/lichess-mcp (21 stars): profile, rating history, games, puzzles via MCP for Claude Desktop.
- krmannix/lichess-client (node): user/games wrappers.
- mattcanty/lichess-cli: plays games (needs OAuth; out of scope).

## Data Layer
- Primary entities: users (profile + perfs snapshot), games (id, players, ratings, result, opening, speed, createdAt), tournaments.
- Sync cursor: games by `since` (createdAt ms) per username.
- FTS/search: game openings + player names over synced games.

## User Vision
- Lichess public API, read-only and keyless only. Drop every endpoint that needs an OAuth token. Respect rate limits (one request at a time; back off on 429).
- Purpose: an agent reads player profiles, ratings history, games export, tournaments, puzzles, and TV/top players.
- (Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.)

## Product Thesis
- Name: lichess-pp-cli
- Why it should exist: no agent-native, keyless Lichess CLI exists. MCP servers are small and auth-oriented; berserk is a library. This gives agents one binary with JSON output, NDJSON handled transparently, polite serialized requests with 429 backoff, plus local game sync for offline opening/result stats.

## Build Priorities
1. Full keyless read surface from the official spec (users, games, puzzles, tv, tournaments arena+swiss, leaderboards, broadcasts, fide, teams, simuls, streamers, crosstable, cloud-eval).
2. Correct NDJSON handling for games export / tournament results / tv channel games; 429 backoff with a 60s wait.
3. Novel: player scouting report (profile + rating trend + recent form) and opening/result stats over exported games.

## Reachability Gate
- Decision: PASS
- Evidence: GET https://lichess.org/api/version -> 200 (2026-12-05); 34 keyless endpoint probes 200 earlier in Phase 1.
- Note: games export returns 404 to curl default User-Agent; the CLI sends its own UA and Accept: application/x-ndjson.
