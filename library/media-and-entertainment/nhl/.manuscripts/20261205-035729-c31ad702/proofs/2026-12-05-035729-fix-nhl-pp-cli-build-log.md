Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# nhl-pp-cli build log

Built:
- Generated surface: 45 typed GET endpoints across api-web.nhle.com/v1, api.nhle.com/stats/rest/en (resource base_url override), and search.d3.nhle.com (endpoint base_url override). All verified live on 2026-12-05.
- Novel (hand-code, internal/cli/nhl_logic.go + one file per command): team next, standings race, h2h, players form, players compare, schedule density. Table-driven tests in nhl_logic_test.go.
- PATCH nhl-live-no-cache: internal/client/live_paths.go + two hooks in client.go so score, scoreboard, gamecenter, game story, schedules, and standings/now bypass the generated 5-minute response cache. Test: live_paths_test.go.

Deferred: none. Dropped before generation: /v1/where-to-watch and /v1/seasons (404 live).
Skipped body fields: none (read-only GET surface).
Generator notes: novel scaffolds default to mcp:read-only "false" and pp:data-source auto; hand-written commands set read-only true and live. Warning pagination_undeterminable for stats summaries (limit without offset param) is cosmetic: start is declared as the offset param.
