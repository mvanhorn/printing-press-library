# Coinbase Exchange CLI Absorb Manifest

Gate decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Accepted the recommended shipping scope, limited to read-only, keyless commands. Dropped (not stubbed): every authenticated/trading/account endpoint (orders, fills, accounts, profiles, transfers, conversions, reports, fees, wrapped-asset stake/redeem, loans, users, address book).

Sources surveyed: ccxt (coinbaseexchange driver), legacy cbpro / coinbasepro-python, Coinbase Exchange REST reference (per-page OpenAPI fragments), CoinGecko-style aggregated CLIs. No MCP server or CLI ships exchange-native local history.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | List products | ccxt fetchMarkets / cbpro get_products | (generated endpoint) products list | --json/--csv/--select, syncable, offline search |
| 2 | Get product | cbpro get_product | (generated endpoint) products get | Typed exit codes, agent output |
| 3 | Ticker | ccxt fetchTicker | (generated endpoint) products ticker | Agent output |
| 4 | 24h stats | cbpro get_product_24hr_stats | (generated endpoint) products stats | Agent output |
| 5 | All-product stats | Exchange docs | (generated endpoint) products stats-all | One call for every pair |
| 6 | Volume summary | Exchange docs | (generated endpoint) products volume-summary | Spot/RFQ/conversion split |
| 7 | Order book L1/L2/L3 | ccxt fetchOrderBook | (generated endpoint) products book | Level enum validated |
| 8 | Recent trades with paging | ccxt fetchTrades | (generated endpoint) products trades | --before/--after cursors |
| 9 | Candles OHLCV | ccxt fetchOHLCV | (generated endpoint) products candles | Array rows converted to objects with id |
| 10 | Currencies list/get | cbpro get_currencies | (generated endpoint) currencies list | Networks and limits, offline search |
| 11 | Server time | cbpro get_time | (generated endpoint) time get | Doctor health probe |
| 12 | Offline search, sync, SQL | printing-press framework | coinbase-exchange-pp-cli sync | Local SQLite mirror of products/currencies |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Market movers | movers --quote USD --by change --limit 20 | hand-code | Joins /products/stats, /products/volume-summary and /products in 3 calls and ranks every pair by computed % change or quote notional; no endpoint ranks pairs. Score 9/10 | Use this command to rank or filter all pairs by move or traded notional. Do NOT use this command for raw per-product stats; use 'products stats-all' instead. |
| 2 | Book depth and slippage | depth BTC-USD --pct 0.1,0.5,1,2 --notional 50000 | hand-code | Walks the level-2 book for spread bps, cumulative depth per % band, imbalance, and slippage of a hypothetical market order. Score 9/10 | Use this command for depth, imbalance and slippage numbers. Do NOT use this command to dump raw book levels; use 'products book' instead. |
| 3 | Candle backfill | backfill BTC-USD --granularity 3600 --since 30d | hand-code | Pages candles past the 300-row cap into a local candles table keyed (product, granularity, time), resumable and rate-limited, reporting gaps. Score 10/10 | Use this command to load or extend candle history in the local store. Do NOT use this command for products or currencies; use 'sync' instead. |
| 4 | Multi-pair quote | quote BTC-USD ETH-USD SOL-USD | hand-code | One stats-all call plus throttled tickers gives last/bid/ask/spread bps/24h % for N pairs in one table. Score 8/10 | Use this command for a compact quote on one or many pairs. Do NOT use this command for the full raw ticker payload of one pair; use 'products ticker' instead. |
| 5 | Trade flow | flow BTC-USD --window 15m --top 5 | hand-code | Pages trades with the cb-after cursor, converts maker side to taker side, computes buy/sell pressure, VWAP and largest prints. Score 8/10 | Use this command for aggregated buy/sell pressure over a time window. Do NOT use this command to list raw trades; use 'products trades' instead. |
| 6 | Pair performance compare | compare BTC-USD ETH-USD --granularity 86400 --window 90d | hand-code | Return, realized volatility, max drawdown and correlation to the first pair from locally backfilled candles. Score 7/10 | none |
| 7 | Listing and status diff | listings | hand-code | Diffs live /products against the last local snapshot to show new, removed and status-changed pairs. Score 6/10 | none |

Stubs: none.
