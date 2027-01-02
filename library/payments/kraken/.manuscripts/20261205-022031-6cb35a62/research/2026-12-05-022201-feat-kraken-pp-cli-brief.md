# Kraken CLI Brief

## API Identity
- Domain: crypto exchange spot market data (Kraken Spot REST, public endpoints only)
- Users: traders, quant hobbyists, analysts, agents that need live prices, candles, books, and trade tape without an account
- Data profile: tickers per pair (24h stats), OHLC candles (up to 720 recent bars, 1m to 15d intervals), L2 order book, grouped book, recent trades with cursor (`last`), recent spreads, asset and asset-pair metadata, system status + maintenance schedule, MiFID pre/post-trade transparency
- Homepage: https://www.kraken.com (docs at https://docs.kraken.com/api/, the `servers` URL in the official spec is https://api.kraken.com/0)
- Data sources: none (single service)

## Spec Source
- Official OpenAPI 3.0 spec: https://docs.kraken.com/openapi/spot-rest.yaml (referenced by the Mintlify docs page `get-ticker-information`, HTTP 200 text/yaml, 689 KB).
- Filtered to the 13 `/public/*` operations (Time, SystemStatus, MaintenanceSchedule, Assets, AssetPairs, Ticker, OHLC, Depth, GroupedBook, Trades, Spread, PreTrade, PostTrade). All `/private/*` (account, trading, funding, earn, algo) dropped: they need API-Key/API-Sign and mutate accounts. Filter script keeps only referenced components and sets `security: []`.

## Reachability Risk
- None. All 13 public endpoints probed live with curl on 2026-12-05 returned HTTP 200 with `{"error":[],"result":...}`. No key, no Cloudflare challenge.
- Rate limits: public endpoints are limited per IP (roughly 1 req/s sustained); errors come back as HTTP 200 with `error: ["EGeneral:Too many requests"]` or `EAPI:Rate limit exceeded`, so the client must check the `error` array, not just status.
- Quirk: pair keys in results are Kraken internal names (`XBTUSD` request -> `XXBTZUSD` key). Assets use `XXBT`, `ZUSD`. OHLC/Trades/Spread rows are positional arrays, not objects.

## Top Workflows
1. Quick quote: last/bid/ask/24h change for one or many pairs (`ticker BTC/USD ETH/USD`).
2. Candles: OHLC for a pair/interval, rendered as typed rows (time, open, high, low, close, vwap, volume, count) for charting or CSV.
3. Book snapshot: top N bids/asks, spread and mid, cumulative depth within X% of mid (liquidity check before an order).
4. Trade tape: recent trades with `since` cursor, buy/sell volume split, VWAP over the window.
5. Health: system status + upcoming maintenance before running a bot.

## Table Stakes
- krakenfx/kraken-cli (848 stars, official, Rust): full trading + MCP; market data commands `ticker`, `ohlc`, `orderbook`, `trades`, `spreads`, `assets`, `pairs`, `status`. Ours must match the public data surface keyless.
- zertrin/clikraken (Python): ticker, depth, last trades, OHLC.
- ccxt: fetchTicker/fetchOHLCV/fetchOrderBook/fetchTrades normalized shapes.
- my-token (terminal price tracker): watchlist display.

## Data Layer
- Primary entities: asset, asset_pair (static metadata, sync once), ticker snapshots (append per sync for local history), ohlc bars (keyed pair+interval+time, idempotent upsert), trades (keyed by trade_id).
- Sync cursor: Trades `last` and OHLC `last` (nanosecond / unix cursors per pair).
- FTS/search: asset pairs by altname/wsname/base/quote so `pairs search sol` works offline.

## Product Thesis
- Name: kraken-pp-cli
- Why it should exist: the official kraken-cli is a trading tool that wants keys and a Rust toolchain; this is a keyless, read-only market-data CLI with typed rows for Kraken's positional arrays, pair-name normalization (BTC/USD, XBTUSD, XXBTZUSD all work), local candle/trade history beyond the 720-bar API window, and agent-native JSON + MCP.

## Build Priorities
1. All 13 public endpoints as commands with friendly names, typed output for OHLC/trades/spread/depth arrays.
2. Pair normalization helper and `quote` multi-pair summary (last, bid, ask, spread bps, 24h change %).
3. `book` analytics: spread, mid, depth within N% of mid, imbalance.
4. Local sync of OHLC/trades to SQLite so history accumulates past the 720-bar API limit; `history` queries.
5. `health` combining SystemStatus + MaintenanceSchedule.

## Reachability Gate
- Decision: PASS
- Evidence: GET https://api.kraken.com/0/public/Time -> 200 (2026-12-05)
