# Coinbase Exchange CLI Brief

## API Identity
- Domain: Public market data for Coinbase Exchange (institutional spot exchange): trading pairs, order book, trades, OHLCV candles, 24h/30d stats, currencies and networks, server time.
- Users: traders, quants, analysts, agents that need spot prices, liquidity and history without an account.
- Data profile: ~850 products, ~520 currencies, live tickers/books (volatile), immutable historical candles and trades.
- Homepage: https://exchange.coinbase.com (docs: https://docs.cdp.coinbase.com/exchange/introduction/welcome)
- Data sources: none (single-service CLI)
- Spec source: no single published OpenAPI document; each REST reference page at docs.cdp.coinbase.com/api-reference/exchange-api/rest-api/* embeds an OpenAPI 3.0.1 fragment for that operation. Fragments for the 10 public endpoints plus /time and /products/stats (documented in the legacy market-data reference, verified live) are merged into one spec.

## Reachability Risk
- None. https://api.exchange.coinbase.com/products returns 200 JSON with no auth. Public rate limit ~10 req/s per IP (burst 15); 429 on excess. Errors are `{"message": "..."}` (404 NotFound for unknown product).
- Probe-safe endpoint used: GET /time

## Top Workflows
1. Quote check: ticker / stats for one or many pairs (`BTC-USD`), spread from level-1 book.
2. History: candles for a pair over a date range at 1m..1d granularity, paging through the 300-candle limit.
3. Market scan: rank all products by 24h volume / % change (products/stats + volume-summary) and filter by quote currency or status.
4. Liquidity: order book depth at level 1/2, depth within X% of mid.
5. Reference data: currencies, supported networks, product increments/min sizes, trading status.

## Table Stakes
- products list/get, ticker, stats, book (level 1/2/3), trades (cursor pagination via cb-after header), candles (granularity 60..86400, start/end), currencies list/get, server time, JSON/CSV output.
- Competitors: ccxt (multi-exchange library, coinbaseexchange driver), coinbase-advanced-py / legacy cbpro (python, deprecated), CoinGecko CLIs (aggregated, not exchange-native). None is a CLI with local history.

## Data Layer
- Primary entities: products, currencies, candles (keyed product+granularity+time), trades (trade_id per product).
- Sync cursor: products/currencies full refresh; candles by time range.
- FTS/search: product id/display_name, currency id/name.

## Product Thesis
- Name: coinbase-exchange-pp-cli
- Why it should exist: one keyless binary that answers "what is BTC doing" and "which pairs moved most" from the exchange of record, keeps candle history locally for offline analysis, and respects the public rate limit.

## Build Priorities
1. All public market-data endpoints with correct candle row -> object conversion (candles arrive as arrays).
2. Market movers / scan across all products (one /products/stats call).
3. Candle history backfill across the 300-row limit into the local store; spread/depth helpers.

## Reachability Gate
- Decision: PASS
- Evidence: GET https://api.exchange.coinbase.com/time returned 200 JSON without auth (2026-12-05)
