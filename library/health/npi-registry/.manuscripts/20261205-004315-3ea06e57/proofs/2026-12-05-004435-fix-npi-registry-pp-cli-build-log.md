Manifest transcendence rows: 5 planned, 5 built. Phase 3 will not pass until all 5 ship.

# npi-registry-pp-cli build log

## Built
- Foundation: internal/client/registry_errors.go maps the NPPES HTTP 200 + {"Errors":[...]} envelope to an APIError (HTTP 400 class, exit 5); hooked into Client.GetWithHeaders for fresh and cached bodies, so error envelopes are never cached as success. Unit tested.
- Store: npi_snapshots table (store/extras.go) caches the last raw record per NPI for cache-first lookups and drift diffs.
- internal/npi: pure logic (parse, Luhn check digit, summary, flatten, license audit, match scoring, diff, roster parsing) with table tests.
- Absorbed: providers search / providers get (generated), validate, providers summary, providers flatten (--by provider|taxonomy|address, --stdin).
- Novel: roster check, providers match, providers diff, providers licenses, officials find.

## Deferred
- None. No stubs.

## Generator limitations found
- No spec field for "HTTP 200 with an error envelope" APIs; had to hand-patch client.GetWithHeaders.
- Non-syncable single-endpoint APIs still get a framework `sync` that is a runtime no-op (dogfood warns "defaultSyncResources empty").
- Generated helpers.go ships 3 dead helpers (hasChangedLocalFlags, requiredInputWaived, retainCLIQueryParams).
