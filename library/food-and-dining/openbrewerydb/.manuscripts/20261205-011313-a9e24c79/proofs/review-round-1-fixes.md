# Review round 1 fixes: openbrewerydb-pp-cli

Greptile round 1 (3/5, 5 findings). All fixed with regression tests:

1. Deleted breweries stayed visible: breweries is now a flat_global reconcile resource, so `sync --resources breweries --full` prunes rows the API no longer returns. Live check: a planted row was removed (reconcile deleted 1, 12753 rows after). `changes` docs now use the full-sync workflow.
2. Partial store looked complete: local near, crawl, pick, gaps, hotspots and changes check `sync_state.last_attempt_complete`. Without a completed sync they set `partial_mirror: true` with a partial-data note, auto mode does not fall back to a partial store, and `changes --save-baseline` refuses.
3. Random selections repeated: `/breweries/random` bypasses the response cache (CLI and MCP share the client path). Live check: two calls returned different breweries.
4. meta/random local fallback used wrong ids: both commands are live-only and reject `--data-source local` with a clear error.
5. Bounds not enforced: `random --size` 1-50 and `list`/`search --per-page` 1-200 are checked locally (exit 2) and in MCP tool calls.

Validation after fixes: go vet clean, go test 1398 passed, full live dogfood 122/122, publish validate passed.

## Review round 2

Greptile round 2 (4/5, no inline threads) asked for a coverage-aware mirror check. A filtered `sync --param by_state=delaware` also finished with `sync_state.last_attempt_complete = 1` (live: 28 rows, flagged complete). Mirror completeness now comes from a separate `brewery_mirror` marker, written only after a complete breweries walk with no `--param`/`--global-param` filters and no incremental window. Live check: after the filtered sync, `near --data-source local` reports `partial_mirror: true`. After `sync --resources breweries --full`, `gaps` reports `partial_mirror: false`. Tests: TestMirrorCompleteRequiresCoverageMarker, TestBreweryMirrorRunQualifies.

## Review round 3

Greptile found that a plain sync resuming from a capped filtered run's cursor never fetches page 1 but still ends complete. The marker now requires the walk to start from the first page, with no resume cursor. Live repro: `sync --param by_state=oregon --max-pages 1` followed by a plain `sync` stored 12659 rows and stays `partial_mirror: true`. A following `sync --full` stored 12753 rows and recorded the mirror. Test: TestResumedSyncDoesNotRecordMirror drives the real sync command against a local fake API, and it fails without the fix.

## Review round 4

Greptile asked that filtered and unfiltered syncs never share a checkpoint. `syncCheckpointScope` now keys the checkpoint by every filter param, not only tenant-scope ones, so a capped `sync --param by_state=oregon --max-pages 1` stores its cursor under `param:by_state=oregon` and a following plain `sync` starts from the unfiltered first page. The mirror marker still requires an unfiltered walk that started at page 1 and reached the end with no `--max-pages` cap. Live repro: the capped filtered run leaves no marker and `partial_mirror: true`; the plain sync then stored 12753 rows, recorded the marker, and `gaps` reports `partial_mirror: false`. Tests: TestPlainSyncDoesNotResumeFilteredCheckpoint runs exactly that sequence against a local fake API and asserts the plain sync fetched the unfiltered first page; TestResumedWalkDoesNotRecordMirror keeps the guard for a plain walk resuming its own capped checkpoint.

## Review round 5 (follow-up PR)

Greptile flagged two items on the follow-up PR. The test counter in `fakeBreweryAPI` is now an `atomic.Int64`, so the sync tests pass under `-race`. The doc comment on `syncCheckpointScope` now describes the filter-keyed checkpoint: every user filter param keys it, so changing any param starts a fresh walk from page 1, and only `--since`/`--dates` stay out of the key.
