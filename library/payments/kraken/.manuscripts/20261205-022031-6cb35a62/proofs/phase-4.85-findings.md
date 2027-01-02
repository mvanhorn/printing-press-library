# Phase 4.85 agentic output review: kraken-pp-cli
status: WARN (5 samples live-checked, candles skipped as a local-store writer)

| Check | Finding | Resolution |
|---|---|---|
| aggregation-coverage | `tape --window 1h` with the page cap covered only the oldest part of the window; newest ~28 min missing, only `partial: true` signalled it | Fixed: tape now fetches the newest 1000 trades first, then pages forward from the window start; a capped run reports `gap_from`/`gap_to` and prints a stderr warning. Default window 15m. |
| format | `largest_prints[].time` raw float epoch while other times were ISO | Fixed: added `time_utc` (RFC3339) alongside the epoch `time`. |
| query-intent | `health --pairs BTC/USD` listed the pair as `XBT/USD` | Fixed: `pair` echoes the requested name; Kraken's wsname moved to `kraken_pair`. |
