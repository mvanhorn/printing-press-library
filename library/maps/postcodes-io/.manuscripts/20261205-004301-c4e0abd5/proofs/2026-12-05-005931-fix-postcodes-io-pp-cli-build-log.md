Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# postcodes-io-pp-cli build log

## Built
- Priority 0/1: generator emitted all 18 absorbed rows from an internal YAML spec (official OpenAPI v20.0.0 + 7 documented endpoints the OpenAPI omits: validate, autocomplete, reverse, outcodes reverse/nearest, places?q, bulk reverse). Resource id_field set (postcode/outcode/code) so lookups cache locally.
- Priority 2 (hand-code, all `pp:data-source live`): enrich, check, distance, closest, rollup, locate. Shared helpers in internal/cli/pcio_helpers.go (normalize/format regex, haversine, distance parsing, 100-per-request bulk chunking, CSV/one-per-line input). Unit tests in pcio_helpers_test.go.
- Every novel command takes inline input (--postcodes/--sites/positional) so the live matrix can exercise the happy path without fixture files.

## Deferred
- None from the manifest.

## Generator limitations found
- response_path: result is not applied to POST endpoints marked mutation:false (postcodes bulk/bulk-reverse print results.result + status).
- "not cached locally (no extractable ID field)" stderr warning still prints for outcodes/terminated/scotland/random reads even with resource id_field set.
- 404 hint text says "Run the 'list' command" on an API with no list endpoints.
- Write tool turned a "﻿" Go escape into a literal BOM (agent tooling, not generator).

## Phase 3 completion gate
- 6/6 novel commands resolve via `<cli> <cmd> --help` with `<cmd> [flags]` usage line.
- dogfood novel_features_check: found == planned, missing [], skipped false.
- dogfood structural verdict WARN: 1 generated dead helper (retainCLIQueryParams), sync no-op (API has no list/sync endpoints).
