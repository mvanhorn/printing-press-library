Manifest transcendence rows: 7 planned, 7 built. Phase 3 will not pass until all 7 ship.

# swiss-transport-pp-cli build log

## Built
- Generated from the official OpenAPI 3.1 (https://transport.opendata.ch/v1/openapi.json) with a derived overlay: servers added, `fields[]`/`via[]`/`transportations[]` exposed as `--fields/--via/--transportations` via x-url-name, `x`/`y` exposed as `--latitude/--longitude`, POST /v1/fare marked x-pp-mutation:false (read-only price lookup), info `/v1/` dropped, x-learn station seeds.
- Absorbed: locations, connections, stationboard, trip, formation, fare, health, doctor (all generated).
- Novel (hand-code, all `pp:data-source live`): next, price, transfers, delays, follow, coach, last. Shared typed model and helpers in internal/cli/transit_model.go. Unit tests in internal/cli/transit_model_test.go (duration parsing, flexible capacity ints, transfer slack incl. walk + real-time, board summary, follow state, coach matching).
- Priority 1 review gate: connections/locations/stationboard/trip `--help`, `--dry-run`, `--json` verified.
- Live smoke (2026-12-05): all 7 novel commands returned real data (Bern-Basel fares CHF 42/21 2nd, IC 61 bicycle coach at sector D, Zürich HB last S12 00:16).

## Deferred
- No price cache in SQLite (the API itself caches prices per route for a week).

## Skipped body fields
- fare takes the whole connection object as its body (stdin); no typed flags.

## Generator notes
- Framework emits project-management commands `load`, `orphans`, `stale` ("workload per assignee") for a transit API with no assignees.
- `--fields`, `--via`, `--transportations` emitted as plain strings (comma-split by appendArrayQueryParam), fine.
