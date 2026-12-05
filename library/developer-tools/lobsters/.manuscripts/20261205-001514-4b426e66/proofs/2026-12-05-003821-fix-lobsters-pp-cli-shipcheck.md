# lobsters-pp-cli shipcheck

Run 1: 7/7 legs PASS, scorecard 94/100 (A). Blocker found: defaultSyncResources empty (bare sync no-op) because Story/Tag types lacked an id field.
Fix: spec id_field short_id (stories.list) and tag (tags.list); regenerated.
Run 2: 7/7 legs PASS, scorecard 94/100 (A); bare `sync` now stores stories and tags (142 records live).
Verify (mock mode): dossier/radar/rising/unseen exec FAIL under mock only (mock server returns non-feed payloads); all six novel commands pass the live sample probe (6/6) and manual live runs.
Remaining warnings: 3 generator-emitted dead helpers (hasChangedLocalFlags, requiredInputWaived, retainCLIQueryParams), template-owned, filed for retro.
Verdict: ship
