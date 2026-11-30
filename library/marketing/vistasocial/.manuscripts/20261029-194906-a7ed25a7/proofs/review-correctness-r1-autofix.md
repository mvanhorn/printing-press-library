# Correctness/reliability — R1 autofix handoff

4 findings autofixed in-place in round 1; source frozen for consolidated round 2 review. No account HTTP calls, account mutations, confirmation flags, publication or git actions.

Changes preserve documented collections as searchable records and retain response metadata, bound documented page/cursor traversal with continuation/repetition checks, require operational scope/projection coverage before certifying absence, and leave merged resource caches in partial/progress state because snapshots do not reconcile departures. The snapshot capture help now describes the supported traversal. Coverage also rejects definitive below-target claims when the projection omits required fields.

## Exact owned files changed

- `internal/snapshots/capture.go`
- `internal/snapshots/normalize.go`
- `internal/snapshots/store.go`
- `internal/snapshots/collections_test.go` (new)
- `internal/ops/collisions.go`
- `internal/ops/readiness.go`
- `internal/ops/waiting.go`
- `internal/ops/coverage.go`
- `internal/ops/scope.go` (new)
- `internal/ops/scope_test.go` (new)
- `internal/cli/ops.go`
- `internal/cli/ops_readiness.go`
- `internal/cli/ops_collisions.go`
- `internal/cli/ops_waiting.go`
- `internal/cli/ops_behavior_test.go`
- `internal/cli/vista_snapshot.go` (one factual help sentence, authorized separately)

## Validation

All final commands used `GOTOOLCHAIN=go1.26.10` and passed:

- `go test -race ./internal/snapshots ./internal/ops`
- `go test -race ./internal/cli -run 'TestOps|TestVistaSnapshot|TestVistaSync' -timeout 60s`
- `go build ./cmd/...`

Behavioral tests cover primary collection extraction/mirroring against 18 checked-in official OpenAPI examples, preservation of report summaries/folder/group context, bounded and resumed page/cursor traversal, repeated-page/cursor termination, explicit continuation overriding matching totals, complete empty operational windows versus incompatible dates/profiles/timezones/filters/projections, age-filtered inbox scope, selection of an older compatible snapshot, and partial checkpoint state for both complete and incomplete selected observations.

A broad CLI test attempted before final validation hung in the concurrently-added auth cancellation test's httptest cleanup. Its stack and exact test were reported to root; the security owner repaired it. No change was made to that test by this reviewer. Final validation above deliberately targets the owned behavioral surface; root will run consolidated full-tree checks and all reviewer personas for round 2.
