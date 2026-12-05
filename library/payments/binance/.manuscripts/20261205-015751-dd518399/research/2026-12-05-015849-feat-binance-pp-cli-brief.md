# Binance Spot Market Data CLI Brief

## API Identity
- Domain: Binance Spot public market data (REST /api/v3 market endpoints)
- Users:
  - Discretionary crypto trader who checks BTC/ETH/SOL prices and the day's top movers on Binance several times a day, and eyeballs spread and book depth before placing a manual order
  - Quant/backtest developer who pulls 1m-1d klines for dozens of USDT pairs into pandas every week and keeps re-downloading the same history because nothing is cached locally
  - Trading-bot builder who must round prices/quantities to each symbol's tick size, step size, and min notional (exchangeInfo filters) or orders get rejected with -1013 filter failures
  - AI agent answering "what is X trading at / is it up today / how liquid is it" that needs small, deterministic JSON without signing or keys
- Data profile: keyless, read-only, high-frequency numeric data; weight-based rate limits (REQUEST_WEIGHT 6000/min per IP, reported in x-mbx-used-weight-1m header)
- Homepage: https://www.binance.com (docs: https://developers.binance.com/docs/binance-spot-api-docs)
- Data sources: none (single service). Runtime base: https://data-api.binance.vision (market-data-only mirror, no key; api.binance.com returns HTTP 451 from US IPs)

## Reachability Risk
- Low for data-api.binance.vision (200 on ticker/price, avgPrice, depth from this host). api.binance.com geo-blocks the US (451). historicalTrades is not served by data-api (404) and requires X-MBX-APIKEY on api.binance.com, so it is dropped.
- Probe-safe endpoint used: GET /api/v3/ping

## Top Workflows
1. "What is BTC trading at right now?" ticker price / bookTicker / avgPrice for one or many symbols
2. 24h and rolling-window movers: ticker/24hr across all symbols, sort by percent change or quote volume
3. Order book depth snapshot with spread, mid, and liquidity within N% of mid
4. Candles (klines) for a symbol/interval/time range for charting or backtests
5. Symbol rules lookup: exchangeInfo filters (tick size, step size, min notional) before placing an order elsewhere

## Table Stakes
- Every keyless /api/v3 market endpoint: ping, time, exchangeInfo, depth, trades, aggTrades, klines, uiKlines, avgPrice, ticker/24hr, ticker/tradingDay, ticker/price, ticker/bookTicker, ticker (rolling window)
- symbols array param support, JSON output, weight awareness
- Competitors: @binance/binance-cli (official npm, covers whole REST API incl. signed), python-binance / ccxt (libraries, not CLIs), several binance MCP servers (most mix trading and account endpoints)

## Data Layer
- Primary entities: symbols (exchangeInfo), klines
- Sync cursor: kline openTime per symbol/interval
- FTS/search: symbol search by base/quote asset

## Product Thesis
- Name: binance-pp-cli
- Why it should exist: an agent-safe, keyless, market-data-only Binance CLI. No signing, no account, no trading surface to misuse; weight-aware; adds movers, spread/liquidity, and symbol-rule helpers the raw API does not compute.

## Build Priorities
1. Full keyless market endpoint coverage on data-api.binance.vision
2. Movers / top-volume ranking from ticker/24hr
3. Book summary (spread, mid, depth within N%) from depth
4. Symbol rules (tick/step/min notional) flattening from exchangeInfo
