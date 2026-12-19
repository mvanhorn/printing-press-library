# Greptile round 1 fixes (PR 2574, head 88a0242 scored 2/5)

| Thread | Fix | Regression test |
|---|---|---|
| compare.go: missing candles distort risk numbers | Log returns only between adjacent buckets (delta == granularity); rows report missing_buckets, coverage_pct, sparse; below 80% coverage volatility and correlation are withheld with a note | TestCompareSkipsReturnsAcrossMissingBuckets |
| mcp/tools.go: MCP candles lack named fields | products_candles MCP tool runs the CLI's candle conversion (applyMCPResponseTransform -> cli.CandleRowsToObjects) before wrapping | TestMCPCandlesReturnNamedFields |
| products_volume-summary.go: offline volume summaries cannot load | Local read uses resource products-volume-summary as a list (what sync writes); products stats-all switched to live-only since its object map is not synced | TestVolumeSummaryLocalReadsSyncedRows (sync against a test server, then --data-source local; fails on the old code) |

Live checks: sync then `products volume-summary --data-source local` returned 3406 local rows. `compare BTC-USD ETH-USD` over 60 daily candles with 3 ETH buckets removed reported missing_buckets 3, coverage 95%, gap-excluded volatility and correlation 0.80.

go vet clean; go test ./... 1391 passed in 19 packages. Full live dogfood re-run: PASS 161/161; acceptance marker refreshed.
