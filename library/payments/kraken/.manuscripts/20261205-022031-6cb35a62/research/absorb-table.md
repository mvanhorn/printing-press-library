### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Server time | krakenfx/kraken-cli `server-time`; krakenex `Time` | (generated endpoint) public get-server-time | keyless, --json/--select |
| 2 | System status | kraken-cli `status`; ccxt fetchStatus | (generated endpoint) public get-system-status | includes upcoming_maintenance/emergency arrays |
| 3 | Maintenance schedule | Kraken docs MaintenanceSchedule | (generated endpoint) public get-maintenance-schedule | agent-readable advisories |
| 4 | Asset info | kraken-cli `assets`; ccxt fetchCurrencies | (generated endpoint) public get-asset-info | local store + offline search after sync |
| 5 | Asset pairs | kraken-cli `pairs`; ccxt fetchMarkets | (generated endpoint) public get-tradable-asset-pairs | info=leverage/fees/margin, offline search |
| 6 | Ticker | kraken-cli `ticker`; clikraken ticker; ccxt fetchTicker | (generated endpoint) public get-ticker-information | multi-pair, --select |
| 7 | OHLC candles | kraken-cli `ohlc`; clikraken ohlc; ccxt fetchOHLCV | (generated endpoint) public get-ohlcdata | interval enum validated |
| 8 | Order book L2 | kraken-cli `orderbook`; clikraken depth; ccxt fetchOrderBook | (generated endpoint) public get-order-book | count limit |
| 9 | Grouped order book | Kraken docs GroupedBook | (generated endpoint) public get-grouped-order-book | depth/grouping |
| 10 | Recent trades | kraken-cli `trades`; clikraken last_trades; ccxt fetchTrades | (generated endpoint) public get-recent-trades | since cursor |
| 11 | Recent spreads | kraken-cli `spreads` | (generated endpoint) public get-recent-spreads | since cursor |
| 12 | Pre-trade transparency | Kraken docs PreTrade | (generated endpoint) public get-pre-trade | MiFID data keyless |
| 13 | Post-trade transparency | Kraken docs PostTrade | (generated endpoint) public get-post-trade | from/to window |
| 14 | Price watch/poll | my-token terminal tracker | (behavior in kraken-pp-cli tail) framework tail polling | agent-friendly NDJSON |
| 15 | Offline sync + search | none (official CLI has no local store) | (behavior in kraken-pp-cli sync) framework sync/search | SQLite store |
Dropped (not stubbed): every /private/* endpoint (balances, orders, trading, funding, earn, algo, subaccounts, websocket token): needs API-Key/API-Sign and mutates accounts. kraken-cli paper trading: requires simulated account state, out of scope for a read-only market-data CLI.
