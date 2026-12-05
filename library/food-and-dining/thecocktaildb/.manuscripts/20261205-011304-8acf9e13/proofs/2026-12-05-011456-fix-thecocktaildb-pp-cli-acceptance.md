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
