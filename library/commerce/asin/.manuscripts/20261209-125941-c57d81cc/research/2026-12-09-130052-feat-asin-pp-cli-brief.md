# Asin CLI Brief

## API Identity
- Domain: Amazon price tracking. One REST API (https://www.asin.dev/api/v1) over a watchlist of Amazon products checked on a schedule (5 min to daily), with price history, offers (who sells and at what price), Amazon search to find an ASIN, and email alerts (price drop, back in stock, target price) across 11 marketplaces (com, co.uk, de, fr, it, es, ca, co.jp, com.br, com.mx, in).
- Users: deal hunters and shoppers waiting for a price, resellers and Amazon sellers watching competitors' Buy Box and offers, affiliate/deal-site editors looking for real drops (not fake "was" prices), procurement buying hardware in bulk, and agents asked "is this a good price right now?".
- Data profile: watchlist products (latest state + per-check price points), ASIN price histories (shared across users, free to read), offer snapshots per ASIN/marketplace, search results, one account document (plan, credits, request quota).
- Homepage: https://www.asin.dev (app https://www.asin.dev/app, docs https://www.asin.dev/docs). Part of the webapi group (same vendor stack as Veille, CaptureKit, HuntAPI, Autom, Piloterr). Official Node CLI @asindev/cli, MCP server at /api/mcp, SDKs in 8 languages, Chrome extension.

## Reachability Risk
- Low. Official OpenAPI 3.1 spec (webapi-sdk `_generator/openapi/asin.json`, 11 operations: 7 GET, 3 POST, 1 PATCH, 1 DELETE). Auth: `Authorization: Bearer asin_…` (securityScheme bearerAuth, top-level security set). Env var: ASIN_API_KEY (official CLI, MCP, SDKs).
- Unauthenticated `GET /account` answers 401 JSON `{"error":{"code":"unauthorized","message":"Missing or invalid API key."}}`; errors are `{error:{code,message}}` with a stable code to branch on.
- Quotas that shape the CLI: free plan = 200 API+MCP requests per month (GET /account not counted) and 30 days of history; /search is free but 30 per hour; /history 600 reads per hour.
- Probe-safe endpoint: `GET /account` (free, never counted).

## API surface and cost
- Free (no credit): GET /account, GET /search (30/h), GET /offers (last read, never reads Amazon), GET /history (600/h), GET /products, GET /products/{id}, PATCH /products/{id}, DELETE /products/{id}.
- 1 credit: POST /offers (reads Amazon; a read under 3 h old by anyone is returned free, charged:false; refunded on failure), POST /products/{id}/check (at most every 5 min), POST /products (adds; the first check costs 1 credit and runs in the background; `wait: true` waits up to 45 s; re-adding returns the same product, 200).
- Ongoing: each scheduled check of a tracked product = 1 credit (daily = ~30/month); alert emails cost 20 (free) / 10 (packs, Starter, lifetime) / 3 (Pro) / 1 (Business) credits.
- Every call except GET /account counts against the free plan's 200 requests a month.

## Top Workflows
1. "Is this a good price?": one ASIN or Amazon link to current price vs 30/90/365-day low, high, average and percentile, from the free history endpoint, with a buy/wait verdict.
2. Watchlist management in bulk: add a list of ASINs/links (file or stdin) with a target price rule, dedup against what is already tracked, cost preview (credits per month at the chosen interval), then pause/resume/retarget/remove in bulk.
3. Drop hunting: which tracked products are at or near their lowest, below target, back in stock, or broken (last_error); the app's tabs (drops, target, out_of_stock, attention, paused) as one command with sorting by % drop.
4. Offer and Buy Box watch for sellers: offers per ASIN (Amazon's own price, cheapest new/used, FBA), and changes since the last snapshot.
5. Account and budget: credits left, monthly burn of the watchlist, runway, request quota left on the free plan, and what an interval change would cost.

## Table Stakes
- Every operation as a typed command (account, search, offers get/fetch, history, products list/get/track/update/delete/check) with flags named after API params; `--json`, `--select`, compact output.
- Accept an Amazon link or short link anywhere an ASIN is expected (the API does it for POST /products; the CLI extracts ASIN + marketplace locally for the GET paths).
- Wait/poll for a product's first check (`checking` false) with a timeout.
- Retries with backoff on 429/5xx; clear exit codes and hints for 401 (bad key), 402/insufficient credits, 429 (search 30/h, history 600/h, free plan 200/month).
- Raw `request` to any path, endpoint listing (official CLI `endpoints`).
- Competitors: official @asindev/cli (Node, 11-command endpoint mirror + `request` + `endpoints`; no batch, no verdicts, no local history, no cost preview), Asin MCP server (endpoint tools). Outside the brand: Keepa (API + `keepa` Python lib; token-metered, no CLI, price history charts and deal finder), CamelCamelCamel (web/email only, no API), Rainforest API / Oxylabs / Piloterr Amazon scrapers (raw product data, no watchlist), PriceBuddy / PriceGhost self-hosted trackers (web UI, scraping).

## Data Layer
- Primary entities: products (watchlist rows with latest state), price points (asin, marketplace, price, in_stock, seller, coupon, checked_at) merged from product history and ASIN history, offer snapshots (asin, marketplace, fetched_at, offers JSON, amazon/lowest new/used), searches (query, marketplace, results), account snapshots (credits over time), a request ledger (path, credits charged, counted against quota).
- Sync cursor: GET /products pages (page/limit) is the full watchlist; per-product history via GET /products/{id}?days=. Price points are de-duplicated on (asin, marketplace, checked_at).
- FTS/search: product titles, brands, sellers; search results titles.

## User Vision
- The user owns Asin and lists each brand's CLI in printing-press-library (Autom, HuntAPI, Piloterr merged; Veille in review). Live tests are run by the user with their own key (ASIN_API_KEY); the agent never reads the keys file and never calls the API with a key. The live matrix must keep credit use and free-plan requests small: one tracked test product added and removed, one check, one offers fetch.

## Product Thesis
- Name: asin-pp-cli ("Asin")
- Why it should exist: one Go binary that answers "is this a good price?" from free history, manages a watchlist in bulk with a credit preview before anything costs, finds the real drops across the watchlist, keeps every price point and offer snapshot locally for offline search and diffs, and tells you what the watchlist costs per month. No Node runtime; agent-native output and an MCP surface.

## Build Priorities
1. Endpoint mirror for all 11 operations (generated), ASIN/link parsing, wait for first check.
2. `verdict` (good-price check from history), `drops` (watchlist ranked by drop / near low / below target / back in stock).
3. `watch add` bulk (file/stdin, dedup, target rule, --max-credits, cost preview) and `watch set` bulk update (pause/resume/interval/target).
4. `budget` (monthly burn, runway, interval what-if), `compare` (one ASIN across marketplaces from history), `offers diff`, `sync` + local `history`/search.

## Example inputs (spec examples)
- ASIN B09DFCB66S (marketplace com), search "wireless earbuds", link https://www.amazon.com/dp/B09DFCB66S.

## Reachability Gate
- Decision: PASS (see phase 09)
- Evidence: `GET https://www.asin.dev/api/v1/account` without a key answered 401 application/json `{"error":{"code":"unauthorized",...}}` from curl, no bot challenge.

## Hosts the CLI parses locally (no requests are sent to them)

Product references are parsed offline to get the ASIN and the marketplace; only
api.asin.dev / www.asin.dev is ever called.

- Marketplace suffixes, from the spec's `marketplace` enum: com, co.uk, de, fr, it, es, ca, co.jp, com.br, com.mx, in.
- Amazon store hosts built from them: www.amazon.com, www.amazon.co.uk, www.amazon.de, www.amazon.fr, www.amazon.it, www.amazon.es, www.amazon.ca, www.amazon.co.jp, www.amazon.com.br, www.amazon.com.mx, www.amazon.in.
- Amazon short-link hosts, which only POST /products resolves (spec: "a short link (amzn.to, a.co…)"): amzn.to, a.co, amzn.eu, amzn.asia, amzn.com.
