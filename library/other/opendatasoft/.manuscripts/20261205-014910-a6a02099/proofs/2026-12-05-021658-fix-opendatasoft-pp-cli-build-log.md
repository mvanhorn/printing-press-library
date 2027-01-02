Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# opendatasoft-pp-cli build log

## Built
- Priority 0: spec overlay adds `x-resource-id: dataset_id` and `x-pp-syncable: true` on /catalog/datasets and raises its page size to 100, so `sync` stores the full catalog (441 datasets on public.opendatasoft.com, live-verified) with each dataset's `fields[]` schema.
- Priority 1: all 16 Explore v2.1 GET endpoints generated under `catalog ...` (get-datasets, get-dataset, get-records, get-record, facets, attachments, export formats, exports). apikey security removed from the overlay (keyless only). Portal switching via OPENDATASOFT_BASE_URL (generated config).
- Priority 2 (hand-code, all live-verified):
  - check: schema-aware identifier scan + zero-row probe; parses ODSQLError "Unknown field" and ranks suggestions by edit distance (popultion -> population).
  - has-field: local join over synced dataset fields, name/label substring + --type filter.
  - shape: metadata + one min/max aggregate call + per-field non-null count (`is not null` count, since count(field) over-counts multivalued text) + top values via group_by; fan-out with fetch_failures accounting; dogfood caps at 5 fields.
  - across: parallel catalog search(...) across portals, per-portal totals, fetch_failures for failed portals, exit 5 only when all fail.
  - changed: live `modified >= cutoff` query newest-first, record-count delta against the synced mirror when present.
  - near: geo_point_2d/geo_shape detection, within_distance + distance ordering.
- Shared helpers in internal/cli/ods_helpers.go with table-driven tests in ods_helpers_test.go.

## Decisions
- Novel `profile` renamed to `shape`: `profile` is a framework command (generator warned and skipped the stub).
- Long descriptions reference generated command names (`catalog get-records`, `catalog get-datasets`).

## Deferred / limits
- None of the approved rows deferred. Private datasets (apikey) intentionally out of scope.

## Generator limitations found
- Novel-feature reserved-name list given to the brainstorm did not include `profile`; generate caught it as a warning, not an error, so the feature silently lost its stub until renamed.
- OpenAPI catalog list with `dataset_id` (no `id`) produced zero default sync resources and a sync that stored 0 rows until `x-resource-id` was added.
- Novel-host check rejects example portal hosts unless they appear in a research artifact; needed discovery/documented-urls.txt.
