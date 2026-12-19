# Phase 4.85 output review: asin-pp-cli

Status: WARN (1 warning), fixed in place.

Sampling ran without an API key: verdict and budget answered 401; watch add, watch set and offers diff were skipped by the live check; drops ran against an empty store.

- format-bugs (warning): `drops` printed `"filters": null` with `--near-low 5` on an empty store, and an empty filter list rendered as null. Fixed: `dropFilters()` builds the list for both branches and starts as `[]`.
- Side fix: `offers diff` was classed as mutating (its leaf is not a read verb), so the live matrix would only have dry-run it. It reads GET /offers by default (`--fetch` opts into the 1-credit POST), so it is now `mcp:read-only: true`.

Ranking and relevance in drops, verdict and budget can only be judged on the live run with a synced watchlist (phase 18).
