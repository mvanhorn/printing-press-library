# Phase 4.95 local code review: coinbase-exchange-pp-cli

Reviewer: independent general-purpose subagent (correctness, security, maintainability), report-only. go vet clean, unit tests passing before fixes.

Verdict before fixes: 0 high, 3 medium, 5 low. All 8 fixed in one round.

| # | Sev | Finding | Fix |
|---|-----|---------|-----|
| 1 | medium | Product IDs were concatenated unescaped into request paths (`?`, `#`, `..` passed through; `quote 'BTC-USD?x#'` returned a zero row) | `validateProductID` (BASE-QUOTE regex, usage error) in quote, depth, flow, backfill, compare; paths built with `cliutil.EscapePathParam` via `productPath` |
| 2 | medium | backfill last window inclusive end could span 301 buckets (e.g. `--since 300d` daily) and be rejected | windows span 299 widths; test covers exact-multiple ranges. Live: `backfill BTC-USD --granularity 86400 --since 300d` completes in 2 requests, 301 rows, 0 gaps |
| 3 | medium | flow did not de-duplicate trades or detect a non-advancing cursor | `seen` set by trade_id, stall detection with note |
| 4 | low | listings could diff a 5-minute cached /products | `fetchProducts(..., fresh)`; listings uses GetNoCache |
| 5 | low | RFC3339Nano snapshot timestamps do not sort as text | fixed-width nanosecond layout |
| 6 | low | empty catalog would be diffed and saved as baseline | returns API error, no diff, no save |
| 7 | low | `parseLookback` overflow on huge d/w values | 10-year cap on all forms; tests for `1e12d`, `100000h` |
| 8 | low | candle granularity inferred from first gap only | smallest positive gap snapped to supported widths, else 0; test added |

Post-fix: gofmt clean, go vet clean, `go test -count=1 ./internal/cli ./internal/client` 298 passed. Spot-checked live: quote rejects bad IDs (exit 2), quote/flow/listings/backfill return live data.
