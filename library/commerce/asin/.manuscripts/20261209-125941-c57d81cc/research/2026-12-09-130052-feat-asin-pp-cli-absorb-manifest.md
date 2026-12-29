# Asin CLI Absorb Manifest

Approved by the user at Phase Gate 1.5 (2026-12-09): 16 absorbed + 6 hand-code transcendence rows. Category: commerce.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Account: plan, credits, quotas | @asindev/cli get-account, Asin MCP get_account | asin-pp-cli account | --select, agent output; free probe used by doctor |
| 2 | Search Amazon for an ASIN | @asindev/cli search-amazon, MCP search_amazon | asin-pp-cli amazon | Marketplace enum, --select asin,title,price, results stored locally |
| 3 | Offers already known | @asindev/cli get-offers, MCP get_offers | asin-pp-cli offers get | Free, Amazon link accepted, snapshot stored |
| 4 | Read offers from Amazon (1 credit) | @asindev/cli fetch-offers, MCP fetch_offers | asin-pp-cli offers fetch | --dry-run, cost shown, charged flag surfaced |
| 5 | Price history of any ASIN | @asindev/cli get-asin-history, MCP get_asin_history | asin-pp-cli history | Points stored locally for offline queries |
| 6 | List tracked products (filters, pages) | @asindev/cli list-products, MCP list_products | asin-pp-cli products list | All pages, filter enum, table/CSV |
| 7 | Track a product | @asindev/cli track-product, MCP track_product | asin-pp-cli products track | --dry-run, --wait, link or ASIN |
| 8 | Get a product with history | @asindev/cli get-product, MCP get_product | asin-pp-cli products get | --days, stored |
| 9 | Update alerts / interval / pause | @asindev/cli update-product, MCP update_product | asin-pp-cli products update | --dry-run, typed flags |
| 10 | Stop tracking | @asindev/cli delete-product, MCP delete_product | asin-pp-cli products delete | --dry-run, confirm |
| 11 | Check price now (1 credit) | @asindev/cli check-product, MCP check_product | asin-pp-cli products check product | --wait, cost noted |
| 12 | Raw request to any path | @asindev/cli request | asin-pp-cli request | --param, --params JSON, GET/POST/PATCH/DELETE |
| 13 | Endpoint listing | @asindev/cli endpoints | asin-pp-cli which | Generated capability index |
| 14 | Wait for a product's first check | SDK track(wait) / API wait:true | asin-pp-cli wait | Poll GET /products/{id} until checking=false with timeout, beyond the API's 45 s |
| 15 | Accept Amazon links and short links | API POST /products, Chrome extension | (behavior in asin-pp-cli verdict) local ASIN + marketplace extraction from links, shared by verdict, watch add and offers diff | Works for the GET paths too (history, offers) |
| 16 | Retries and typed errors (401, 402 credits, 429 search/history/free-plan quota) | SDKs | (behavior in asin-pp-cli doctor) error hints and exit codes | Clear hint per error.code |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Good-price verdict (10/10) | verdict | hand-code | Per-window low/high/avg and percentile from free history plus a buy/wait/fair rule; --was checks a claimed list price | Use this command to judge whether a price is good. Do NOT use it for the raw price-point list; use 'history' instead. |
| 2 | Watchlist drop hunt (10/10) | drops | hand-code | Local join of synced products and price points: % drop, distance to low, below target, back in stock, broken, in one ranked view | Use this command to rank and combine drop signals across the whole watchlist. Do NOT use it for one server-side tab page; use 'products list --filter' instead. |
| 3 | Bulk watch add (9/10) | watch add | hand-code | Local ASIN/link parsing, dedup against the local watchlist, target rule from free history, credit preview and --max-credits cap | Use this command to add many products with dedup and a cost preview. Do NOT use it for a single plain add; use 'products track' instead. |
| 4 | Credit budget (9/10) | budget | hand-code | Joins the free account document with local intervals: monthly burn, runway, requests left, what-if savings | Use this command for burn, runway and what-if costs. Do NOT use it for the raw plan and quota document; use 'account' instead. |
| 5 | Bulk watch set (7/10) | watch set | hand-code | Selection from the local store, bulk free PATCH, credit delta for interval changes | Use this command to change several tracked products at once. Do NOT use it for one product's fields; use 'products update' instead. |
| 6 | Offer diff (7/10) | offers diff | hand-code | Free GET /offers compared with the previous local offer snapshot; --fetch opts into the 1-credit read | Use this command to see what changed in offers since the last snapshot. Do NOT use it for the current offer list; use 'offers get' instead. |
