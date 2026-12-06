# Acceptance Report: coinbase-exchange

Level: Full Dogfood (live, keyless public API, dogfood caps flow at 2 pages and backfill at 2 requests)
Tests: 161/161 passed, 0 failed, 112 skipped (framework commands and the mutating/local-only paths the runner does not exercise live)
Failures: none
Fixes applied before this run: 8 (Phase 4.95 code-review round, see phase-4.95-findings.md)
  - product ID validation and path escaping in quote, depth, flow, backfill, compare
  - backfill windows capped at 300 inclusive buckets
  - flow trade de-duplication and stalled-cursor detection
  - listings reads /products uncached, refuses empty catalogs, fixed-width snapshot timestamps
  - lookback cap at 10 years; candle granularity inference from the smallest gap
Printing Press issues: 3 (for retro)
  - candles endpoint returns array rows; generator stores/prints them unconverted
  - /products/stats object-map response treated as a syncable list with no endpoint-level opt-out
  - 5-minute response cache applies to live market-data GETs by default
Gate: PASS
