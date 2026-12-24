# Kraken CLI Absorb Manifest

Gate decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Accepted recommended scope: read-only, keyless; all private/trading endpoints dropped (not stubbed). No stubs.

## Absorb Manifest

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
| 14 | Watchlist price display | my-token terminal tracker | (behavior in kraken-pp-cli movers) --pairs watchlist rows with last, change %, spread | computed fields; build note: framework tail has no pollable resources for this API, so the watchlist lives in movers (agent manifest correction under overnight batch authorization) |
| 15 | Offline local store | none (official CLI has no local store) | (behavior in kraken-pp-cli candles pull) local SQLite candle history | SQLite store; build note: generator emitted no framework sync because Kraken payloads are pair-keyed positional arrays, so the local store is the candles table (agent manifest correction under overnight batch authorization) |
Dropped (not stubbed): every /private/* endpoint (balances, orders, trading, funding, earn, algo, subaccounts, websocket token): needs API-Key/API-Sign and mutates accounts. kraken-cli paper trading: requires simulated account state, out of scope for a read-only market-data CLI.

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|-------|--------------|------------------------|------------------|
| 1 | Order-book depth bands | book depth | 9/10 | hand-code | One Depth call turned into mid, spread bps, cumulative depth inside % bands, imbalance; competitors print raw levels | Use this command to measure liquidity near the mid (spread, depth within N% bands, imbalance). Do NOT use this command to estimate the fill price of a specific order size; use 'book impact' instead. |
| 2 | Market-impact estimate | book impact | 9/10 | hand-code | Walks the live ladder for a hypothetical size: avg fill, worst price, slippage bps, levels consumed; places no order | Use this command to estimate the average fill price and slippage for a given order size. Do NOT use this command for overall liquidity or imbalance near the mid; use 'book depth' instead. |
| 3 | Trade-tape flow summary | tape | 8/10 | hand-code | Cursor-pages Trades over a window and aggregates buy/sell, market/limit, VWAP, largest prints | Use this command for a live summary of recent executed trades (buy/sell split, VWAP, large prints) over a short window. Do NOT use this command for candles or history older than the live window; use 'candles' instead. |
| 4 | Top movers and watchlist rows | movers | 8/10 | hand-code | Joins unfiltered Ticker with AssetPairs to filter by quote and compute change %, quote volume, spread bps | Use this command to rank pairs by 24h change, quote volume, or spread, or to get a computed summary row for a watchlist. Do NOT use this command for the raw Kraken ticker payload of specific pairs; use 'public get-ticker-information' instead. |
| 5 | Exchange go/no-go gate | health | 8/10 | hand-code | SystemStatus + MaintenanceSchedule + per-pair AssetPairs status into one exit-code verdict | none |
| 6 | Candles from the local store | candles | 8/10 | hand-code | Local SQLite candle history that accumulates past the 720-bar API window, resampled to any interval (2h, 4h, 12h). Agent reframe at build planning: history is accumulated by `candles pull` (live OHLC fetch, idempotent upsert into a local candles table) instead of generic trades sync, because Kraken trades/ohlc payloads are pair-keyed positional arrays the generic sync cannot row-ify | Use this command for OHLC history at any interval built from the local store, including beyond Kraken's 720-bar limit. Do NOT use this command for a live summary of the last few minutes or hours of trading flow; use 'tape' instead. |

Hand-code: 6 (book depth, book impact, tape, movers, health, candles + candles pull). Spec-emits: 0. Stubs: none.
Killed candidates and customer model: see novel-features-brainstorm.md.
