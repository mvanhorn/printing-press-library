Manifest transcendence rows: 7 planned, 0 built. Phase 3 will not pass until all 7 ship.
Manifest transcendence rows: 7 planned, 7 built.

## Built
- Generated endpoints: formula get/list, cask get/list, rankings top/formulae/casks, security, bottles; framework sync/search/sql.
- Hand-code (internal/cli): brew_catalog.go (catalog loader, alias/oldname/old_token resolution, grouped analytics + security fetchers, dependency walks), compare, audit, deprecated, impact, build-failures, trending, versions, deps, uses (deps/uses wired via novelCommandHooks).
- Tests: brew_catalog_test.go table tests for count parsing, Brewfile parsing, audit, dep walks, impact, version families, deprecations, build-failure and trending ranking.

## Decisions
- Dropped x-cache: bulk catalog refresh is ~50 MB, so a pre-read auto-refresh on `formula get` cost 42 s; manual `sync` plus hints instead.
- Renamed operationIds for clean commands (formula list, rankings top/formulae/casks).
- compare/build-failures/trending are live (small per-item and analytics files); audit/deprecated/impact/versions/deps/uses read the synced catalog and enrich with live analytics when reachable.
- Aliases (python -> python@3.15) are notes in audit, not problems; oldnames/old_tokens count as renames.

## Deferred
- None. No skipped body fields (all GET).

## Generator limitations found
- Generator validate gate wipes the shared ~/.cache/printing-press/go-build with an in-process mutex only; parallel generate runs in separate processes race ("unlinkat ... directory not empty"). Worked around with a per-lane GOCACHE.
