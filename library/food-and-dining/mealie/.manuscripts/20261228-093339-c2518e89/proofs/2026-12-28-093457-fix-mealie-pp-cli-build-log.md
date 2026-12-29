Manifest transcendence rows: 8 planned, 8 built. Phase 3 will not pass until all 8 ship.

# Mealie build log

## Built
- Transcendence (8/8): recipes ingest, tonight, dupes, scale, made, rediscover, unparsed, backup.
- Absorbed hand-code (11/11): shopping add/check/clear-checked, plan add/week/shopping-list, cook, recipes untagged/organize/note/parse-ingredients.
- Pure logic in `internal/kitchen` with table tests; command logic tests in `internal/cli/mealie_logic_test.go`.
- Spec overlay (`research/overlay.py`, `research/names.py`): bearer auth, placeholder server, dropped `accept-language`, resource and command names for all 288 operations.

## Behavior verified against the live instance (v3.33.0, `pp-test` data)
- parse-ingredients: preview writes nothing; apply keeps 3 lines, links 2 foods, is idempotent.
- organize: creates and applies tag, category, tool; repeat run adds no duplicates.
- note: two appends give two notes, ingredients and tags kept.
- scale/tonight: quantities scale; lines without quantity are flagged.
- plan and shopping flows, including Mealie's own item merging.
- rediscover: excludes recipes by plan entry and, separately, by lastMade.
- backup: downloads a readable zip, prunes only `mealie_*.zip`, server copy removed after the test.
- recipes ingest: skips a known source URL (tracking params ignored); imports a new one.
- multipart image and asset upload.

## Fixed during build
- Merge preview dropped ingredients that had a food but no display text.
- Backup pruning ordered by filename, which misorders server versions.
- Ingest did not report the new recipe's name.

## Not tested live (by design)
- admin-backups upload/restore, migrations, zip import, avatar upload, AI import, maintenance, webhooks, email.

## Deviations
- rediscover and unparsed read live data: recipe listings carry no lastMade and the store holds no ingredient detail.

## Generator notes (retro candidates)
- FastAPI operationIds with flat paths gave names like `households create-mealplans-3`; needed a per-operation overlay.
- `internal/cli/which.go` is not gofmt-clean when promoted rows are present.
- `.../empty` list endpoints are synced as separate resources, duplicating rows.
