Manifest transcendence rows: 7 planned, 7 built. Phase 3 will not pass until all 7 ship.

# coinbase-exchange-pp-cli build log

## Built
- Priority 0/1 (generated): products list/get/ticker/stats/stats-all/volume-summary/book/trades/candles, currencies list/get, time get; sync/search/sql over products, currencies, products-volume-summary.
- Priority 2 (hand-code, 7/7): movers, depth, backfill, quote, flow, compare, listings.
  - Shared helpers: internal/cli/market_helpers.go (candle row conversion, lookback parsing, stats/products fetch), internal/cli/candle_store.go (cbx_candles and cbx_product_snapshots tables).
  - Tests: internal/cli/market_logic_test.go (candle parsing, movers ranking, depth bands and book walk, taker flow, compare stats, backfill windows, listings diff), internal/client/livepaths_test.go.

## Hand edits to generated files
- internal/cli/products_candles.go: candle array rows converted to objects with id `<product>:<granularity>:<time>` before output.
- internal/client/client.go + new internal/client/livepaths.go: live market-data paths (ticker, stats, book, trades, candles, volume-summary, products/stats, time) bypass the 5-minute response cache; only the product and currency catalogs are cacheable.
- internal/cli/sync.go defaultSyncResources and internal/cli/channel_workflow.go: dropped products-stats (object keyed by product, not a list; synced as one opaque row).

## Deferred / limitations
- Trades pagination uses the trade_id cursor (`--after`) rather than reading the cb-after response header; flow computes the next cursor from the oldest trade_id in each page, which matches cb-after.
- Generator limitation: object-shaped list responses (map keyed by id) are classified syncable and stored as one row; there is only a resource-level `syncable` switch, not an endpoint-level one.
- No skipped body fields (read-only GET surface).
