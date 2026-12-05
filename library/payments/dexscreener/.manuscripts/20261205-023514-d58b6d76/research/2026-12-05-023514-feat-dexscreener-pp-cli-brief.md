# DEX Screener CLI Brief

## API Identity
- Domain: on-chain DEX market data (pairs/pools, tokens, profiles, boosts, takeovers, ads, metas) across 80+ chains (solana, ethereum, base, bsc, ...).
- Users: crypto traders, token researchers, bot/agent builders, analysts watching new launches.
- Data profile: keyless, read-only JSON over https://api.dexscreener.com. Live market data (price, liquidity, volume, txns, priceChange over m5/h1/h6/h24). Responses carry `cache-control: public, max-age=60`.
- Homepage: https://dexscreener.com (docs at https://docs.dexscreener.com/api/reference, official OpenAPI at https://openapi.gitbook.com/o/F3EJQhITOlKtqJoq3nND/spec/dex-screener-api.yaml)
- Data sources: none (single-service CLI)

## Reachability Risk
- None. All 12 documented endpoints returned 200 from a plain curl on 2026-12-05 with no key. Documented per-endpoint limits: 300 req/min for pairs/search/tokens/token-pairs, 60 req/min for profiles/boosts/takeovers/ads/orders/metas.
- Spec drift: official spec types token-profiles responses as a single object; live responses are arrays. Spec corrected locally before generation.

## Top Workflows
1. Search pairs by symbol/name/address (`search WETH`, `search SOL/USDC`), ranked by liquidity.
2. Look up a pair by chain + pair address; get price, liquidity, 24h volume, price change.
3. All pools for a token on a chain (`token-pairs`), and batch price lookup for up to 30 tokens (`tokens`).
4. Discovery feeds: latest token profiles, boosted tokens, top boosts, community takeovers, ads, trending metas.
5. Check whether a token paid for DEX Screener orders/boosts (`orders`).

## Table Stakes
- Every documented endpoint as a command, JSON output, --select field projection, table output.
- Respect rate limits client-side (60 vs 300/min buckets) with backoff on 429.
- Chain id + address arguments; comma-separated batch token lookup.

## Data Layer
- Primary entities: pairs (id = chainId + pairAddress), token profiles/boosts (id = chainId + tokenAddress), metas (slug).
- Sync cursor: none (feeds are latest-N snapshots). Local store is for snapshot history (watch price/liquidity over time), not caching live prices.
- FTS/search: local search over stored pairs/profiles.

## Product Thesis
- Name: dexscreener-pp-cli
- Why it should exist: no maintained Go/agent-native CLI for DEX Screener; existing wrappers are thin npm/PyPI SDKs (dexscreener npm, dexscreener PyPI, MCP servers) without rate-limit-aware batching, liquidity filtering, or snapshot history. Novel: best-pool resolution for a token, multi-token price board, liquidity/volume filters, snapshot diff.

## Build Priorities
1. All 12 endpoints, read-only, with correct rate-limit buckets and no long-lived response cache for live price data.
2. Novel: `best-pool` (highest-liquidity pair for a token), `price` board for many tokens, `filter` flags (min liquidity/volume) on search.
3. Snapshot history in SQLite for watched pairs.
