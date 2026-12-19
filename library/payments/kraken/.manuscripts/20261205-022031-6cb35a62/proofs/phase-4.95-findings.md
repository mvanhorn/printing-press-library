# Phase 4.95 local code review: kraken-pp-cli

Review path: direct subagent review (correctness, security, maintainability lenses) over hand-authored files.
Findings: 11, all fixed in 1 round, regression tests added (TestReviewRegressions), live re-checked.

1. tape --top -1 panicked: now usage error.
2. Generated 5 minute response cache served stale market data: krakenGet uses GetNoCache.
3. Forming candle marked complete: resampleAt requires period end.
4. movers --min-volume default hid crypto-quoted pairs and explicit --pairs: default only applies to fiat/stablecoin quotes.
5. Quote values rounded to 2 decimals (wrong for XBT quotes): 8 decimals.
6. book impact accepted negative/NaN sizes: rejected.
7. health skipped maintenance events with unparsable schedules: now blocks with a reason.
8. tape largest_prints null on empty: always [].
9. Partial tape coverage reported to=now: newest-first fetch plus gap_from/gap_to.
10. canonPair ignored Kraken internal names (XXBTZUSD): normalized.
11. Shape errors in book, health, candles pull bypassed shapeErr: routed.

Security: no secrets, keyless API, read-only; local SQLite only under user data dir.
