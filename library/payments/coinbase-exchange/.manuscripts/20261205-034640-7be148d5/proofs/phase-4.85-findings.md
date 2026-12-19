# Phase 4.85 output review findings (coinbase-exchange-pp-cli)

status: WARN (2 warnings, 7/7 sampled features plausible)

1. flow: default --max-pages 5 covered ~71s of a 15m BTC-USD window. Fixed: default --max-pages raised to 60, output adds covered_seconds, and the note states the covered span vs the requested window.
2. compare: with no local candles, metric fields printed as 0. Fixed: metrics are null when there is no data and the note names the missing granularity.
