Manifest transcendence rows: 7 planned, 7 built. Phase 3 will not pass until all 7 ship.

# xkcd-pp-cli build log

## Priority 0 (foundation)
- Store: `xkcd_comics` table + `xkcd_comics_fts` (FTS5, porter) + `xkcd_meta` (fresh cursor), added via `internal/store/extras.go` migrateExtras.
- `sync` (hand-built; the spec has no list endpoint so the generator emitted no sync/search): incremental, newest-first, skips #404, bounded worker pool (--concurrency 4, max 8) with per-worker --delay 200ms, --max, --full, --latest-only, --db. Dogfood env caps to 5 comics.
- `search` (FTS5 all-words / --any).

## Priority 1 (absorbed)
1 comics latest (generated) | 2 comics get (generated) | 3 random (local-first, live fallback skipping 404) | 4+5 search + sync | 6 download | 7 permalink in cite output.

## Priority 2 (transcendence, all hand-code)
relevant, cite, fresh, on-this-day, published, refs, mirror. All read-only against xkcd.com; fresh writes only the local cursor; mirror/download write local files.

## Verified
- Full live sync: 3332 comics stored (latest #3333, #404 skipped).
- Unit tests: xkcd_logic_test.go (dates, parse, FTS query building, citations, ref extraction, windows, store search incl. negative + dedupe).
- Completion gate: every approved path resolves (`<path> [flags]` usage line); dogfood novel_features_check planned 7 found 7.

## Deferred / limitations
- None deferred. No skipped body fields (GET-only API).

## Generator findings (retro)
- Spec with no list endpoints emits no sync/search/sql framework commands; hand-built them.
- Generated helpers.go shipped 4 dead helpers (requiredInputWaived, hasChangedLocalFlags, retainCLIQueryParams, retainExplicitQueryParams) for a spec whose endpoints have no query params; dogfood then FAILs on dead functions. Removed by hand.
