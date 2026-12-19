# dexscreener-pp-cli absorb manifest

Accepted under overnight batch authorization (2026-12-05), lane policy rev 2: agent decision, read-only scope, nothing dropped for paid plans (API is keyless). No stubs.

Sources: openSVM/dexscreener-mcp-server (TS MCP), janswist/mcp-dexscreener, dexscreener (PyPI), dexscreener-python (PyPI, rate-limit + 429 retry), dexscreener-sdk (npm).

## Absorbed
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-------------|--------------------|-------------|
| 1 | Search pairs | all wrappers | (generated endpoint) search pairs | --select, --csv, agent output |
| 2 | Get pair(s) by chain/address | openSVM MCP | (generated endpoint) pairs get | comma batch |
| 3 | Pairs for many tokens | dexscreener-sdk | (generated endpoint) tokens get | up to 30 addrs |
| 4 | Pools of a token | dexscreener-sdk | (generated endpoint) token-pairs get | |
| 5 | Latest token profiles | openSVM MCP | (generated endpoint) token-profiles latest | sync to SQLite |
| 6 | Recent profile updates | dexscreener-sdk | (generated endpoint) token-profiles recent-updates | |
| 7 | Community takeovers | dexscreener-sdk | (generated endpoint) community-takeovers latest | |
| 8 | Ads | docs | (generated endpoint) ads latest | |
| 9 | Latest boosts | openSVM MCP | (generated endpoint) token-boosts latest | |
| 10 | Top boosts | openSVM MCP | (generated endpoint) token-boosts top | |
| 11 | Paid orders for token | openSVM MCP | (generated endpoint) orders get | |
| 12 | Trending metas / meta detail | docs | (generated endpoint) metas trending / metas meta | |
| 13 | Rate limiting 60/300 per min + 429 backoff | dexscreener-python | (behavior in dexscreener-pp-cli search) per-path limiter buckets | no long response cache for live prices |

## Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Canonical pool resolver | best-pool | hand-code | ranks all pools by liquidity with quote filter and price spread | Use this command to find which single pool to trade or price ONE token from. Do NOT use it to price many tokens at once; use 'price' instead. Do NOT use it for risk flags; use 'vet' instead. |
| 2 | Multi-token price board | price | hand-code | chunks unlimited addresses into 30-address calls, collapses to best pair | Use this command for current prices of many tokens in one table. Do NOT use it to see change since a previous check; use 'snapshot --diff' instead. |
| 3 | Filtered live pair screener | screen | hand-code | liquidity/volume/age/buy-ratio filters the API lacks | Use this command to find live pairs matching a query with thresholds. Do NOT use it to query synced data; use 'search'. Do NOT use it to discover promoted tokens; use 'fresh'. |
| 4 | Promoted-launch radar | fresh | hand-code | unions 4 feeds, dedupes, enriches with market data | Use this command to see tokens DEX Screener is surfacing, enriched and filtered. Do NOT use it when you have a search term; use 'screen'. |
| 5 | Token due-diligence sheet | vet | hand-code | joins pools + paid orders into threshold flags | Use this command for red flags and paid-promotion history for ONE token. Do NOT use it to pick a pool; use 'best-pool'. |
| 6 | Snapshot history with diff | snapshot | hand-code | API has no history; local SQLite snapshots + diff | Use this command to record pair state and see change since last snapshot. Do NOT use it just to read prices; use 'price'. |

Scores: best-pool 8, price 8, screen 8, vet 8, fresh 7, snapshot 7. Hand-code: 6, spec-emits: 0.
