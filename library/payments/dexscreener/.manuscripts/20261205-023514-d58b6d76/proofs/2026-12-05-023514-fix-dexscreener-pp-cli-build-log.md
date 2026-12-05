Manifest transcendence rows: 6 planned, 0 built. Phase 3 will not pass until all 6 ship.
Built: 6 of 6 (best-pool, price, screen, fresh, vet, snapshot) in internal/cli with shared helpers in dex_market.go and table tests in dex_market_test.go.
Absorbed: all 12 endpoints generated (pairs get/search, tokens, token-pairs, token-profiles latest/recent-updates, community-takeovers, ads, token-boosts latest/top, orders, metas list-trending/get), all GET with mcp:read-only true.
Rate limiting: spec x-pp-default-rate-limit 1 rps (60/min), which satisfies both the 60/min and 300/min documented buckets; adaptive limiter backs off on 429.
Hand patches: responseCacheTTL 5m -> 60s (matches upstream cache-control max-age=60, so live prices are never served stale beyond the API's own cache); resourceIDFieldOverrides add pairs/token_pairs/tokens = chainId+pairAddress. Novel commands use GetNoCache.
Deferred: none. Skipped body fields: none (GET-only API).
Generator note: x-resource-id on pair-carrying paths did not populate resourceIDFieldOverrides for pairs/token_pairs/tokens (pairs nested under "pairs" key or path has params).
