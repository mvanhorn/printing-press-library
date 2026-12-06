Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# endoflife-pp-cli build log

Built (hand-code, internal/cli): eol_data.go (shared /products/full loader, version-to-cycle matcher, status classifier, filter validation, sanitized table renderer), stack_check.go, upcoming.go, upgrade_path.go, compare.go, resolve.go, fresh.go, eol_data_test.go (table tests for matchCycle, eolStatus, splitIdentifier, splitProductVersion, compareTargets).
Generated: 11 endpoint commands (products products/full/product, products releases product/product-latest, categories categories/products-category, tags tags/products, identifiers identifier-types/by-type). GET / skipped by the generator (no resource name) - it only lists the three API sections and adds no data.

Data strategy: every novel command reads one GET /products/full (all ~490 products with every release, ~2.9 MB from the CDN) through the generated client, so retries, rate limiting and the 5-minute response cache apply. --no-cache forces a refetch. Annotated pp:data-source live.

Deferred: nothing approved. Skipped body fields: none (read-only GET API).

Generator limitations found:
- No sync/search/SQLite surface emitted: every endoflife.date response is a multi-key envelope {schema_version, generated_at, total, result:[...]}; the profiler did not treat `result` as a list wrapper, so no syncable resources were found. Manifest rows 13-14 re-dispositioned.
- Cross-spec `generate --force` after a research.json headline change refused to merge (TEMPLATED-VALUE-DRIFT in agent_context.go/root.go) and left a partial tree (no go.sum, .printing-press.json, manifest.json). Recovered by generating into a clean directory and re-applying hand files.
- dogfood WARN: generated dead flag maxAge and dead helpers hasChangedLocalFlags, requiredInputWaived, retainCLIQueryParams (generator-emitted, unused when no sync surface exists).

Live acceptance (2026-12-05): stack check python@3.9 nodejs@22 postgresql@16.4 node@20 nosuch@1 --warn-days 365 -> eol/warn/ok(behind 16.16)/eol(alias node->nodejs)/unknown-product, exit 1. stack check python@3.12 nodejs@22 -> ok/ok exit 0. upcoming --days 120 --category database -> 8 rows sorted by date, all dates inside window. upcoming --category nosuch -> exit 2 listing categories. upgrade-path nodejs@18 --lts-only -> 26 (877d, recommended), 24, 22. compare postgresql 13 16 -> 13 eol (-387d), 16 ok (705d). resolve pkg:npm/react@17.0.2, cpe nodejs 20.11.0, unknown purl -> react 17 / nodejs 20 eol / unknown-identifier. fresh --days 7 -> 202 rows newest first.
