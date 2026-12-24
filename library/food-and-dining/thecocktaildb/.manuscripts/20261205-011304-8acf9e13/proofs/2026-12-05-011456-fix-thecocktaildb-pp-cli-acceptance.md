Acceptance Report: thecocktaildb
  Level: Full Dogfood (live, keyless free API, --allow-destructive limited to the sandboxed local store)
  Tests: 169/169 passed (102 skipped by runner rules: no positional, generated mutating framework commands, blocked fixtures)
  Failures: none
  Fixes applied: 3
    - CLI fix: first-use catalog sweep took ~19s at the client's 2/s auto start rate; sweep now uses 4 workers at a 5/s ceiling (~10s) unless --rate-limit is set.
    - CLI fix: an earlier 8/s burst tripped transient HTTP 429 (exit 7) on 7 rows; lowered to 5/s, rerun clean.
    - CLI fix (Phase 4.85/4.95 carry-over): range measures, thin-catalog notes, partial-row auto-refresh, dedupe, digit names, NaN servings.
  Printing Press issues: 2
    - live dogfood hollow matcher does not credit a novel feature that names a parent command ("bar") from its passing subcommands; worked around by making bare `bar` list the bar.
    - scorecard --live-check uses a 10s per-feature budget with no dogfood/verify env, so a novel command whose first use fills a local cache from a search-only API times out and caps Insight at 4.
  Gate: PASS

Greptile round 1 (PR 2550) fixes: partial sweeps keep failed letters pending (no sync stamp, retried next use); catalog refresh and lazy fills refuse under THECOCKTAILDB_NO_LOCAL_DATA=1; complete sweeps upsert then prune stale rows in one transaction so a failed refresh keeps the old catalog; drinks random bypasses the response cache; unlock counts citrus juice/peel as one purchase; recipe JSON always carries measure (null when absent) and keeps it under --agent. Tests added for each. Publish live gate after fixes: 147/147 pass.
Greptile round 2 fixes: the pending-letter retry in makeable/unlock/pick runs on its own 15s budget (independent of --timeout) and falls back to the stored drinks when it fails; a complete sweep that ends with pending letters records its start, and the retry that finishes those letters prunes retired drinks and clears the markers in one transaction (CompleteCatalogSweep). Tests: TestLoadCatalogRetryUsesOwnBudgetAndFallsBack, TestPendingRetryCompletingSweepPrunesRetired. Publish live gate after fixes: 147/147 pass.


## Round 3 (Greptile P1: overlapping refreshes)

- Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
- Replaced the timestamp cutoff (sweep_started) with sweep generations. Every catalog writer (full sweep, pending retry, catalog refresh) commits through store.CommitCatalog, one BEGIN IMMEDIATE transaction that is exclusive across processes. Rows carry `_ppCatalogGen`. A full sweep starts generation N+1. A retry commits only against the generation it read at start and writes nothing if a newer one exists. Rows of older generations are pruned, and the sync state is saved, only in the commit that completes every letter of a generation.
- The sweep client now bypasses the response cache so a refresh sees current API data.
- New test TestOverlappingRetryAndFailingRefreshKeepValidDrinks: a gen-1 retry blocks on b, a full refresh fails on c (gen 2), then the retry is released. It asserts the retry writes nothing, all 36 drinks survive, pending stays c, and a gen-2 retry then completes and prunes. go test ./... passes, and internal/cli passes under -race.
- Live dogfood re-run: verdict PASS, 147 passed, 0 failed, 123 skipped. Marker refreshed in both proof copies.
