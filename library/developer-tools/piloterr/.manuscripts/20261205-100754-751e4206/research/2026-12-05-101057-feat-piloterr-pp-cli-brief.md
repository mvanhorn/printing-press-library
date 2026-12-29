# Piloterr CLI Brief

## API Identity
- Domain: web scraping and structured web data. One REST API (https://api.piloterr.com) with 392 documented endpoints: SERP (Google search/news/maps/images/shopping/jobs/videos/autocomplete/AI mode, Bing, DuckDuckGo, Brave, Yahoo), generic website tools (crawler, headless rendering with browser instructions, WebUnlocker for bot-protected pages, screenshots, technology detection, email/phone extraction, antibot detection), and per-site extractors (Amazon, Walmart, eBay and ~100 retailers; LinkedIn, Crunchbase, Trustpilot, Glassdoor, PitchBook, Owler for companies and people; Zillow, Redfin, Realtor and ~40 real-estate portals; Yelp, Indeed, Upwork and more).
- Users: growth and sales teams (lead enrichment: company by domain, LinkedIn company/profile, Crunchbase, Trustpilot rating), SEO and market researchers (SERP tracking by location/language), e-commerce analysts (Amazon/Walmart/eBay price and offer monitoring), proptech (Zillow/Redfin/Realtor listings), AI agents and RAG pipelines that need a page's HTML or search results without running their own proxies and headless browsers.
- Data profile: stateless request/response. Each call returns one JSON document (object or array; crawler/rendering/webunlocker return the page HTML as a JSON string; screenshot returns an image or PDF). Account data: usage (credits given/consumed/remaining, subscription, packs, quotas, rate limits, renewal date). Async jobs on /v1/jobs/{id} for any call made with is_async=true.
- Homepage: https://www.piloterr.com (the official CLI and MCP READMEs link it; dashboard at https://app.piloterr.com, OpenAPI at https://app.piloterr.com/openapi).

## Reachability Risk
- None. Official documented API; the user owns Piloterr. OpenAPI 3.1 spec maintained in webapi-sdk/_generator/openapi/piloterr.json (392 paths, each GET + POST mirror). Single `x-api-key` header (securityScheme ApiKeyAuth). Env var PILOTERR_API_KEY (same name as the official @piloterr/cli, @piloterr/mcp and SDKs).
- `/v2/stats` is enabled per account: HTTP 403 means "contact support to activate it" (feature gate, not auth failure).
- 401 also covers rate limiting ("Rate limit exceeded..." message); 402 = out of credits.
- Probe-safe endpoint: `GET /v2/usage` (free, account-scoped). `GET /v1/jobs/{id}` polling is free.

## Spec trim (46 of 392 paths, GET only)
The POST mirrors are dropped (same params as a JSON body); the per-site long tail stays reachable through the official CLI's `request` or a later amend. Kept, by group:
- Account (free): /v2/usage, /v2/stats, /v1/jobs/{id}
- Search: /v2/google/{search,news,maps,images,shopping,jobs,videos}, /v2/google/search/{autocomplete,ai}, /v2/bing/search, /v2/duckduckgo/search
- Website: /v2/website/{crawler,rendering,webunlocker,screenshot,technology,email_phone_extractor,antibot}
- Commerce: /v2/amazon/{product,search,product/offer}, /v2/walmart/{product,search}, /v2/ebay/{product,search}
- Companies and people: /v2/linkedin/{company/info,profile/info,job/search,job/info,post/info}, /v2/crunchbase/{company/info,people/info,funding_rounds}, /v2/trustpilot/company/info, /v2/glassdoor/company/info, /v2/company (company database by domain), /v2/domain/whois
- Real estate: /v2/zillow/{property,search}, /v2/redfin/property, /v2/realtor/property
- Local: /v2/yelp/{business,reviews}
- Selection evidence: the user's own framework packages (langchain/crewai/haystack/dify/gpt-researcher) and Hermes/Pipedream components all centre on google/search, website/crawler, website/rendering, webunlocker, usage, then amazon_product, linkedin_company/profile, website_technology, company database; the task named Google, crawler/rendering, Amazon, LinkedIn company, Crunchbase, Trustpilot, Zillow.

## Credit costs (from the spec's per-endpoint "Credit cost")
- 1 credit: google search/news/images/shopping/jobs/videos/autocomplete, bing, duckduckgo, website crawler/technology/email_phone_extractor/antibot, amazon product/search/offer, linkedin *, trustpilot, company, domain whois, redfin property
- 2 credits: website rendering, website screenshot, walmart product/search, crunchbase *, glassdoor company, realtor property, yelp business/reviews
- 3 credits: google maps, google search/ai, website webunlocker, ebay product/search, zillow property/search
- Free: usage, jobs, stats

## Top Workflows
1. "Get me this page": try crawler (1 cr), fall back to rendering (2 cr) when the DOM is empty, then webunlocker (3 cr) when bot-protected. Today the caller hand-codes this escalation ladder; the antibot endpoint can tell which rung to start on.
2. SERP research: Google search for a query across locations/languages/pages, news and maps; extract organic URLs and feed them into the crawler.
3. Company enrichment from a domain: company database + LinkedIn company (domain reverse lookup) + Crunchbase + Trustpilot + website technology + whois, merged into one profile. Today this is 5-6 calls and a manual merge.
4. Product/price monitoring: Amazon product + offers (ASIN, domain), Walmart, eBay, re-run on a schedule and diff prices.
5. Real-estate lookups: Zillow/Redfin/Realtor property by URL or address.
6. Account hygiene: credits remaining, renewal date, spend per endpoint before a batch.

## Table Stakes
- Every kept endpoint as a typed command with flags named after API params, `--json`, `--fields` projection passthrough, `--soft-fail`, `--is-async` + job polling.
- Retries on 5xx/429 with backoff; clear exit codes for 401 (incl. rate limit), 402 (credits), 403 (stats gate).
- Screenshot saved to a file (binary response).
- Competitors: official @piloterr/cli (Node, 392 thin commands, `request` passthrough, `--params` JSON, `-o` file save; no waiting, batching, history or cost view), @piloterr/mcp (same catalog as MCP tools, hosted at mcp.piloterr.com), official SDKs in 7 languages (endpoint methods + wait_for_job + batch). Third parties: Composio and Scalekit hosted Piloterr toolkits, Pipedream app. Outside the brand: ScraperAPI, Scrape.do, SerpApi, Bright Data (each covers a slice).

## Data Layer
- Primary entities: requests made by this CLI (endpoint, params hash, credits, status, timestamp, response cached), companies (merged enrichment profile keyed by domain), products (ASIN/URL with price snapshots over time), SERP snapshots (query + location + date to ranked URLs), async jobs, usage snapshots.
- Sync cursor: none server-side (no list endpoints). The store records what this CLI fetched, so cache hits, history, diffs and spend work offline.
- FTS/search: titles, URLs, company names and domains across cached responses.

## User Vision
- The user owns Piloterr. Live tests are run by the user with their own key (PILOTERR_API_KEY) through packages/printing-press/run_piloterr_dogfood.sh; the agent never reads the keys file. Calls cost credits, so the live matrix should stay small and prefer 1-credit endpoints. BrowserSolver stays out of scope.

## Product Thesis
- Name: piloterr-pp-cli ("Piloterr")
- Why it should exist: the official CLI mirrors every endpoint but stops at one call. This one adds the workflows people hand-code on top: crawl-with-escalation, domain-to-company enrichment in one command, SERP-to-pages pipelines, credit cost estimates and a local cache that stops paying twice for the same request, plus price/SERP diffs over time.

## Build Priorities
1. Endpoint mirror for the 46 kept endpoints (generated), screenshot to file.
2. `fetch` with the crawler, rendering, webunlocker escalation ladder (antibot hint optional).
3. `enrich <domain>`: company database + LinkedIn company + Crunchbase + Trustpilot + technology, merged, with per-source credit cost and partial-failure tolerance.
4. Local cache/history with cost accounting; `cost` estimate before a batch; `batch` over a list of inputs with a credit cap.
5. Snapshot diffs: product price watch and SERP rank change.

## Example inputs (from the spec examples)
- Google search: `best electric cars 2024`; Amazon product: `B09DFCB66S` (domain `com`); LinkedIn company: `https://www.linkedin.com/company/ferrari` or domain `guideflow.com`; crawler/rendering: `https://example.com`.

## Reachability Gate
- Decision: PASS. `GET https://api.piloterr.com/v2/usage` without a key returned HTTP 401 `{"error":"Invalid API Key"}` (expected: auth required; the user runs live tests with their own key).
