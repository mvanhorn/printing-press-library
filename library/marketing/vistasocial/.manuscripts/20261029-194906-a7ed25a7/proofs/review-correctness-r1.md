# Phase 17 — correctness/reliability, round 1

Review path: direct reviewer subagent, correctness/reliability persona. Read-only review; no worktree source changes, HTTP/account writes, confirmation flags, git actions or publication. Go toolchain: `GOTOOLCHAIN=go1.26.10`.

## Findings

### R1-C1 [P2] Documented collections are retained as wrappers, leaving the searchable mirror empty

- Locations: `internal/snapshots/normalize.go:95-115`; `internal/snapshots/store.go:199-200`.
- The generic normalizer recognizes only `items`, `rows`, and `results`. Official OpenAPI collections use `projects`, `tasks`, `automations`, `ideas`, and nested `data` (shared calendars, macros, trend listeners, media). Those responses become one wrapper object without a stable ID, so `Mirror` skips them. `sync --resources projects` reports one observed row but mirrors none; local search/query cannot find actual projects. This is not a report-only aggregate: these are explicit default sync collections.
- Related identity case within the same record-extraction contract: `tagsSearch` is already an object array, but its documented upstream identity is `_id`. `StableID` omits `_id`, so both official example tag rows are skipped despite being ordinary resource records.
- Repro: overlay probe loads the checked-in 200 response examples and the real catalog schemas. Results: automationsSearch/ideasSearch/projectsList/tasksSearch/sharedCalendarsList each `observed=1 stable_ids=0 single_object=true`; tagsSearch `observed=2 stable_ids=0`. No network used.
- Fix: normalize collection paths per operation/schema rather than blindly flattening every array in report objects. Preserve envelope metadata, then recognize the documented stable identity fields for each collection (including tag `_id`). Add fixtures from these existing OpenAPI examples and assert mirror counts/searchability.

### R1-C2 [P1] A page-based collection is marked complete while upstream explicitly says another page exists

- Location: `internal/snapshots/capture.go:136-140`; marker handling in `internal/snapshots/normalize.go:127-130`.
- Capture treats absence of `skip`/`offset` plus absence of `limit` as proof that the collection is exhaustive. `automationsSearch` and `ideasSearch` declare a `page` request control, and their responses expose `hasNextPage` / `has_next_page`. These markers are ignored, so the first page is unconditionally complete. The issue remains even after fixing wrapper extraction: the completeness branch itself incorrectly certifies an unwalked paginated endpoint. `SelectionScope` also removes `page`, allowing different page selections to look compatible to the changes ledger.
- Repro: actual `automationsSearch` schema, synthetic response `{"ok":true,"data":{"automations":[{"id":"synthetic"}],"page":1,"hasNextPage":true}}`, starting page 1, maxPages 5 => exactly one fetch and `complete=true`.
- Fix: follow the documented page/cursor controls and their explicit continuation markers, with bounded/repeated-page protection. Until a traversal is implemented, stop after the first page with `complete=false`; do not infer completeness from the absence of a `limit` property. A nonzero/noninitial page must remain partial.

### R1-C3 [P1] Operational checks certify requested windows that the selected snapshot never observed

- Locations: `internal/ops/collisions.go:50-54`; `internal/ops/readiness.go:65-72`; `internal/ops/waiting.go:81-84`. Selection cause: `internal/cli/ops.go:134-163` only compares profile IDs for these checks.
- `complete` is recalculated from the source snapshot's completeness plus row validity, without proving that its date bounds and other selection filters cover the operational request. The raw observation scope is included in metadata, but the top-level result claims completeness for the executed check, and the explanatory partial-scope reason is suppressed. This can clear an entirely unobserved calendar/backlog.
- Repro A: complete posts snapshot restricted to Oct 1–2, 2026 and SCHEDULED for profile 1; run collisions/readiness for Nov 2–8, 2026. Both return zero results and `meta.complete=true`.
- Repro B: complete unanswered inbox snapshot restricted by `received_after=2026-11-01T00:00:00Z`; evaluate waiting on Nov 2 with `older-than=7d`. It returns zero rows and `complete=true`, although the selection excludes every item old enough to qualify.
- Fix: implement per-operation scope containment, including date/timezone bounds, requested profiles, and narrowing filters such as publication IDs/tags/received bounds. Select a snapshot that covers the request where available; otherwise retain observed matches but set complete false and a scope-specific reason. Reuse the conservative pattern already implemented for coverage. Include snapshot projections in validity checks so absent projected fields cannot certify an empty result.

### R1-C4 [P2] Mirroring a partial observation overwrites the sync checkpoint as completed

- Location: `internal/snapshots/store.go:191`; completed checkpoint contract: `internal/store/store.go:4809-4821`; consumer: `internal/mcp/tools.go:630-634` and `mcpSQLEnvelope`.
- `Mirror` calls `SaveSyncStateAt` for every snapshot, including max-pages/limit-bounded snapshots. That helper writes `last_attempt_complete=1` unconditionally. Consequently MCP SQL returns `store_status=ready` without its partial-data warning even when the latest snapshot is explicitly incomplete; a failed/incomplete resource walk can also have its conservative state erased by a bounded capture.
- Repro: create a temporary SQLite DB, mirror one synthetic profile from `Snapshot{Complete:false}`, then read sync_state with a separate read-only connection. Output: `snapshot complete=false; persisted last_attempt_complete=1`.
- Fix: retain the snapshot's completeness in its checkpoint and use progress/incomplete state for partial captures. Do not publish a completed collection watermark from a bounded selection. Keep scope provenance with the checkpoint so a completed filtered subset is not promoted to whole-resource readiness.

## Validation and evidence

- All existing focused suites pass: `go test ./internal/ops ./internal/snapshots ./internal/cli ./internal/store ./internal/client ./internal/mcp ./cmd/...`.
- The review-only Go overlay maps a virtual test file to a proof file outside WORK. It changes no actual source files. Reproduction command: `GOTOOLCHAIN=go1.26.10 go test -overlay <RUN>/proofs/review-correctness-r1-overlay.json ./internal/ops -run TestReviewR1 -v`.
- Probe files: `review-correctness-r1-probe_test.go`, `review-correctness-r1-overlay.json`, `review-correctness-r1-probe.log`, all under RUN/proofs. Only synthetic values and existing documentation fixtures are inspected; logs contain counts/statuses only.
- No in-scope changes performed. No out-of-scope retro findings confirmed. Convergence not yet evaluated; these four findings are awaiting consolidation.
