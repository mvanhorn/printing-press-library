# NHL CLI Brief

## API Identity
- Domain: Professional ice hockey (NHL) live and historical data.
- Users: fans, fantasy players, bettors doing research, sports data hobbyists, agents answering "what's the score / who leads the league".
- Data profile: keyless, read-only JSON. Two hosts: api-web.nhle.com/v1 (gamecenter, schedule, standings, rosters, players, leaders) and api.nhle.com/stats/rest/en (stats tables: teams, franchises, seasons, skater/goalie/team summaries with cayenneExp filters). Player search lives on search.d3.nhle.com/api/v1. "/now" paths 307-redirect to dated paths.
- Homepage: https://www.nhl.com (the NHL.com site and app consume these endpoints).
- Data sources: none (single service, three NHL-operated hosts).
- Status: unofficial and undocumented. No OpenAPI. Community references: gitlab.com/dword4/nhlapi, github.com/Zmalski/NHL-API-Reference.

## Reachability Risk
- Low. All 46 probed endpoints returned 200 from plain curl on 2026-12-05 except /v1/where-to-watch and /v1/seasons (404, dropped). Old statsapi.web.nhl.com was retired in 2023; the community docs track the new hosts. Shapes can change without notice.
- Probe-safe endpoint used: GET /v1/standings/now

## Top Workflows
1. Tonight's slate and live scores (score/now, score/{date}, scoreboard/now).
2. Standings now or on a date, by division/conference/wildcard.
3. Team schedule (week/month/season) and current roster.
4. Game drill-down: boxscore, play-by-play, landing (scoring summary).
5. Player profile + game log; league leaders by category.

## Table Stakes
- Standings, schedule, scores, boxscore, play-by-play, roster, player landing, game log, skater/goalie leaders, player search, playoff bracket, draft picks/rankings, stats-rest team/franchise/season lists.
- Competitors: nhl-api-py (PyPI), nhl-api (npm wrappers), ESPN CLI in the library covers NHL scores only shallowly.

## Data Layer
- Primary entities: teams (stats rest team list), seasons, standings snapshots, games (from schedule), players (roster).
- Sync cursor: none; small reference tables (team, franchise, season) can be synced. Live scores are never cached for long.
- FTS/search: player search via search.d3 endpoint; local search over synced teams.

## Product Thesis
- Name: nhl-pp-cli
- Why it should exist: one keyless binary for every common NHL question, agent-friendly JSON, with compound commands (team "next game", standings by division, head-to-head) that the raw API cannot answer in one call.

## Build Priorities
1. Full read surface from api-web v1 (standings, schedule, scores, gamecenter, roster, player, leaders).
2. Stats REST reference tables and summaries (team, franchise, season, skater/goalie summary).
3. Novel compound commands: team next/last game, standings by division, player compare.
