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
