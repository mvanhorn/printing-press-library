### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Account: plan, credits, quotas | @asindev/cli get-account, Asin MCP get_account | (generated endpoint) account get-account | --select, agent output; free probe used by doctor |
| 2 | Search Amazon for an ASIN | @asindev/cli search-amazon, MCP search_amazon | (generated endpoint) search search-amazon | Marketplace enum, --select asin,title,price, results stored locally |
| 3 | Offers already known | @asindev/cli get-offers, MCP get_offers | (generated endpoint) offers get-offers | Free, Amazon link accepted, snapshot stored |
| 4 | Read offers from Amazon (1 credit) | @asindev/cli fetch-offers, MCP fetch_offers | (generated endpoint) offers fetch-offers | --dry-run, cost shown, charged flag surfaced |
| 5 | Price history of any ASIN | @asindev/cli get-asin-history, MCP get_asin_history | (generated endpoint) history get-asin-history | Points stored locally for offline queries |
| 6 | List tracked products (filters, pages) | @asindev/cli list-products, MCP list_products | (generated endpoint) products list-products | All pages, filter enum, table/CSV |
| 7 | Track a product | @asindev/cli track-product, MCP track_product | (generated endpoint) products track-product | --dry-run, --wait, link or ASIN |
| 8 | Get a product with history | @asindev/cli get-product, MCP get_product | (generated endpoint) products get-product | --days, stored |
| 9 | Update alerts / interval / pause | @asindev/cli update-product, MCP update_product | (generated endpoint) products update-product | --dry-run, typed flags |
| 10 | Stop tracking | @asindev/cli delete-product, MCP delete_product | (generated endpoint) products delete-product | --dry-run, confirm |
| 11 | Check price now (1 credit) | @asindev/cli check-product, MCP check_product | (generated endpoint) products check-product | --wait, cost noted |
| 12 | Raw request to any path | @asindev/cli request | asin-pp-cli request | --param, --params JSON, GET/POST/PATCH/DELETE |
| 13 | Endpoint listing | @asindev/cli endpoints | asin-pp-cli which | Generated capability index |
| 14 | Wait for a product's first check | SDK track(wait) / API wait:true | asin-pp-cli wait | Poll GET /products/{id} until checking=false with timeout, beyond the API's 45 s |
| 15 | Accept Amazon links and short links | API POST /products, Chrome extension | (behavior in asin-pp-cli asin parse) local ASIN + marketplace extraction | Works for the GET paths too (history, offers) |
| 16 | Retries and typed errors (401, 402 credits, 429 search/history/free-plan quota) | SDKs | (behavior in asin-pp-cli doctor) error hints and exit codes | Clear hint per error.code |
