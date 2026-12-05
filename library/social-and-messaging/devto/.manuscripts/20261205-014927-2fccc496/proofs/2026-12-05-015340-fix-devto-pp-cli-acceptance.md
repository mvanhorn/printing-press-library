# devto-pp-cli live acceptance (Phase 18)
Level: full. Auth: none (keyless public dev.to reads).
Run 1: 160/169 passed. Failures and fixes:
- organizations get: /api/organizations returns 404 on dev.to (endpoint not served). Dropped from spec, CLI, MCP and docs.
- comments get-by-article-id: run with no --a-id, dev.to 404s. Added Example and pp:happy-args --a-id=5152084.
- trends get-idorslug / trends articles get-trend: spec example slug ruby-3-4-release does not exist. Fixture switched to live trend id 347.
- tag-pulse error_path: invalid tag accepted. Now validates dev.to tag shape and exits 2.
Run 2: 166/166 passed, gate PASS (phase5-acceptance.json written by the runner).
Shipcheck after fixes: PASS 7/7, scorecard 96/100.
Decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
Post-polish re-run: shipcheck PASS, live matrix {"matrix_size":166,"tests_passed":166}

Publish live gate: first two runs hit a dev.to 429 on organizations get-username (dogfood mode had zero retries). Patched devto-dogfood-rate-limit-retry (one Retry-After retry under dogfood only); rerun 166/166 pass.

Greptile round 1 fixes (sync checkpoint keyed by row filters, newest synced_at wins on duplicates, live feeds bypass response cache): full live matrix {"matrix_size":166,"tests_passed":166}
