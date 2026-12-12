# Phase 4.95 code review findings (binance-pp-cli)

Review path: direct subagent dispatch, round 1. All findings autofixed.

- H1 live commands read through the 5-minute response cache: fetchTicker24/fetchOrderBook/klines now use GetNoCache.
- H2 3d klines open one day off the epoch grid: klineGridOffset (3d = 86400000) applied in expectedOpenTimes; test added.
- H3 --max-bars truncation was silent: stderr warning when the budget stops the walk.
- M1 unbounded lookback: --since capped at 10 years and 5,000,000 expected bars; test added.
- M2 BINANCE_NO_LOCAL_DATA still opened SQLite: candles now serves live and skips the store.
- M3 invalid symbol (-1121) mapped to not found (exit 3) via marketErr; docs updated.
- M4, L4, L5, L7, L8, L9: book truncation flag, notional exact compare, zero qty, help text, weight text.
- L1 --gaps with no cache prints a report with note "no local cache yet".
- L2 partial pages saved before an error returns.

Verification: go vet, go test ./internal/cli ok; live smoke of candles 3d/gaps/max-bars/no-local-data/lookback cap.
