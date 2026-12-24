# Polish (Phase 5.5): dexscreener-pp-cli

Scorecard 95 -> 97, verify 100% -> 100%, dogfood WARN -> PASS, gosec (hand-written code) 1 -> 0, tools-audit 0 pending.

Fixes applied:
- Removed dead generated helper retainExplicitQueryParams (dead code 4/5 -> 5/5).
- G304 in readAddressFile: filepath.Clean plus a narrow nosec for the operator-chosen --file path.
- screen: flags copycat, untraded-liquidity and price-outlier pairs in a `suspect` field, sorts them after clean pairs, adds `suspect_pairs`; help text updated.
- best-pool and vet: `pools_truncated` when the API returns its 30-pair cap; vet human output shows "30+".
- Unit tests for suspect flagging and pool truncation.

Skipped: 51 gosec findings in generator-emitted files (retro); Cache Freshness 5/10 and Error Handling 8/10 are template scoring.

ship_recommendation: ship
