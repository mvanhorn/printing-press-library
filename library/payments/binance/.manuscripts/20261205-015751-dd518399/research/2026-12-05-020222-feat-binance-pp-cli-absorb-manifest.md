# Binance Spot Market Data CLI Absorb Manifest

Accepted under overnight batch authorization (2026-12-05), lane policy rev 2: agent decision, read-only commands only, no credentialed or paid features. historicalTrades dropped (requires X-MBX-APIKEY and is not served by data-api.binance.vision). All signed/trading/account/wallet/sapi endpoints dropped.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-------------|--------------------|-------------|
| 1 | Ping / server time | @binance/binance-cli | (generated endpoint) ping ping; (generated endpoint) time time | keyless, JSON, typed exit codes |
| 2 | Exchange info | @binance/binance-cli, ccxt load_markets | (generated endpoint) exchange-info exchange-info | symbols/permissions filters, --select |
| 3 | Order book depth | binance-mcp get_order_book | (generated endpoint) depth depth | --select, CSV |
| 4 | Recent trades | @binance/binance-cli | (generated endpoint) trades trades | --select, CSV |
| 5 | Aggregate trades | python-binance | (generated endpoint) agg-trades agg-trades | time window flags |
| 6 | Klines / UI klines | python-binance, binance-mcp | (generated endpoint) klines klines; (generated endpoint) ui-klines ui-klines | CSV for pandas |
| 7 | Average price | @binance/binance-cli | (generated endpoint) avg-price avg-price | |
| 8 | 24h / trading-day / price / book / rolling tickers | binance-mcp, @binance/binance-cli | (generated endpoint) ticker * | multi-symbol, --select |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|-------|--------------|------------------------|------------------|
| 1 | Market movers | movers | 10/10 | hand-code | One weight-80 ticker/24hr call joined with exchangeInfo TRADING status, filtered by quote asset and min quote volume, ranked | Use this command for market-wide rankings ("top gainers", "highest volume USDT pairs"). Do NOT use this command for one named symbol's move today; use 'pulse' instead. |
| 2 | Book summary | book | 10/10 | hand-code | Walks depth into mid, spread bps, % band liquidity, imbalance, slippage for a notional | Use this command for a detailed order-book liquidity breakdown of one symbol (bands, slippage for a size). Do NOT use this command for a quick price/change/liquidity overview; use 'pulse' instead. |
| 3 | Symbol rules and order check | rules | 10/10 | hand-code | Flattens PRICE_FILTER/LOT_SIZE/NOTIONAL; with --price/--qty rounds to tick/step and reports per-filter pass/fail | none |
| 4 | Local-first candles | candles | 9/10 | hand-code | Local SQLite kline cache keyed by symbol/interval/openTime; fetches only missing ranges; --gaps report | Use this command to get a cached candle series for one symbol/interval/range, filling only missing bars. Do NOT use it for the live latest candle; use 'klines'. |
| 5 | Symbol pulse | pulse | 8/10 | hand-code | Joins ticker/24hr + depth(limit=100) + rules into one compact object per symbol | Use this command for a one-shot "price, is it up, how liquid" answer on named symbols. Do NOT use it for market-wide rankings (use 'movers') or a detailed depth/slippage breakdown (use 'book'). |

Stubs: none.
