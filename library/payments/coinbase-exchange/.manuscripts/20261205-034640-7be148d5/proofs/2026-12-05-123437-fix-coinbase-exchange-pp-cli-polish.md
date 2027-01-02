# Phase 5.5 polish: coinbase-exchange-pp-cli

Scorecard 97 -> 97, verify 100% -> 100%, go vet 0 -> 0, hand-written gosec findings 6 -> 0, tools-audit 0 pending.

Fixes:
- Handled rows.Close() errors in internal/cli/listings.go and internal/cli/candle_store.go (gosec G104).
- depth `mid` rounded to 9 decimals (removes float artifacts).
- backfill example changed to daily 90d for BTC-USD ETH-USD so the documented compare example has data; README/SKILL regenerated from research.json.

Skipped: polish's 10s live-check timeout on `flow BTC-USD --window 15m` during a very heavy BTC trading day (about 60 pages needed). The CLI default --timeout is 60s and flow warns when coverage is partial. 49 gosec findings in generator-emitted files are retro candidates.

Post-polish live dogfood re-run: PASS 161/161 (acceptance marker refreshed to the final source fingerprint).
ship_recommendation: ship
