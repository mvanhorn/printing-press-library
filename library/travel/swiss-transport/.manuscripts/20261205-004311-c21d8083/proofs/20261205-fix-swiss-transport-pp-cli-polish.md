# Phase 5.5 polish: swiss-transport-pp-cli

Scorecard 97 -> 97, verify 100% -> 100%, tools-audit 0 pending, dogfood PASS, ship_recommendation: ship.

Fixes applied:
- last: the API ignores `page` for these queries; replaced page paging with a forward time cursor (latest departure + 1 min) and 3-hour backward steps. Zürich HB-Winterthur on a Saturday now finds the 03:35 SN6 night train, complete: true.
- follow: train_number field and table column; bare numbers list trains only when one matches (stderr note on hidden trips), new --all-modes; wrong category names the right one; as_of in Europe/Zurich.
- research.json, README, SKILL, which.go: "IC 707" example corrected to "IR 707".
- TestJourneyNumber added; gofmt applied.

Skipped: 48 gosec findings, all in generator-emitted files (retro candidates); Cache Freshness 5/10 by design (real-time API); verify execute score 2 on positional-arg novel commands (mock harness limit, all pass); coach train destination text comes from upstream journey data.
