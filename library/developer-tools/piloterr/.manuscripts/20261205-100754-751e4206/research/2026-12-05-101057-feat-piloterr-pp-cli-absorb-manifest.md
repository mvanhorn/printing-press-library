# Piloterr absorb manifest

Sources: official @piloterr/cli (Node, 392 commands + request + endpoints), @piloterr/mcp (same catalog, hosted at mcp.piloterr.com), official SDKs (python/node/go/ruby/php/java/dotnet: endpoint methods, wait_for_job, batch), the user's framework packages (langchain/crewai/haystack/dify/gpt-researcher Piloterr tools), Hermes plugin, Pipedream components; hosted third-party toolkits (Composio, Scalekit). Spec trimmed to 46 GET endpoints of 392 (see brief).

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Account usage and credits | @piloterr/cli usage; @piloterr/mcp usage; SDK usage() | (generated endpoint) usage | --select credits/subscription, free, typed exit codes |
| 2 | Engine/endpoint health stats | @piloterr/cli stats; SDK stats() | (generated endpoint) stats | 403 explained as a per-account feature gate |
| 3 | Async job poll | @piloterr/cli jobs; SDK jobs() | (generated endpoint) jobs | free polling, job recorded locally |
| 4 | Google search, news, maps, images, shopping, jobs, videos, autocomplete, AI mode | @piloterr/cli google-*; @piloterr/mcp; SDK google_*; langchain/crewai/haystack/dify Piloterr tools | (generated endpoint) google search (and siblings) | flags named after API params, --select projection, response cached |
| 5 | Bing and DuckDuckGo search | @piloterr/cli bing-search, duckduckgo-search | (generated endpoint) bing search / duckduckgo search | same |
| 6 | Website crawler, rendering, webunlocker | @piloterr/cli website-*; langchain/crewai/dify crawler+rendering tools; Pipedream get-website-crawler | (generated endpoint) website crawler / rendering / webunlocker | HTML to stdout or file |
| 7 | Website screenshot (image/PDF) saved to file | @piloterr/cli website-screenshot -o | (generated endpoint) website screenshot | binary response to --output file, never to the terminal |
| 8 | Website technology, email/phone extractor, antibot detection | @piloterr/cli; Pipedream get-website-technology; Hermes website_antibot | (generated endpoint) website technology / email-phone-extractor / antibot | --select projection |
| 9 | Amazon product, search, offers; Walmart product/search; eBay product/search | @piloterr/cli; Hermes amazon_product | (generated endpoint) amazon product (and siblings) | --select projection, cached for price history |
| 10 | LinkedIn company/profile/job search/job/post; Crunchbase company/people/funding rounds; Trustpilot; Glassdoor; company database; domain whois | @piloterr/cli; Hermes linkedin_company/profile; Pipedream get-company-database | (generated endpoint) linkedin company-info (and siblings) | domain reverse lookup flags, cached |
| 11 | Zillow property/search, Redfin, Realtor; Yelp business/reviews | @piloterr/cli | (generated endpoint) zillow property (and siblings) | cached |
| 12 | Shared params fields / is_async / soft_fail | spec components; @piloterr/cli flags | (behavior in piloterr-pp-cli google search) --fields, --is-async, --soft-fail on every endpoint | consistent across endpoints |
| 13 | Retries on 429/5xx with backoff | SDKs | (behavior in piloterr-pp-cli google search) generated client retry/backoff | shared by all commands |
| 14 | Wait for an async job until terminal (CompletedJob/Error/NotFound/BadRequest) | SDK wait_for_job | piloterr-pp-cli wait | progress on stderr, --timeout, exit code per terminal status |
| 15 | Concurrent batch helper | SDK batch() | piloterr-pp-cli batch | bounded --concurrency, resumable, --max-credits guard, cache-aware |
| 16 | Raw request to any of the 392 documented paths | @piloterr/cli request | piloterr-pp-cli request | GET with --param k=v reaches the long tail the trimmed spec leaves out; cost looked up from the embedded catalog; cached |
| 17 | List commands and their HTTP paths | @piloterr/cli endpoints | (behavior in piloterr-pp-cli which) framework capability index | natural-language lookup |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Score | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|-------|------------------------|------------------|
| 1 | Escalating fetch | piloterr-pp-cli fetch | hand-code | 10/10 | Crawler, then rendering, then webunlocker on an empty DOM or challenge page (optional antibot verdict for the first rung), with rung and credits recorded per URL and a local cache so a URL is not paid twice | Use this command to get the HTML of known URLs. Do NOT use this command when you start from a search query; use 'serp pages' instead. |
| 2 | Domain enrichment | piloterr-pp-cli enrich | hand-code | 10/10 | Fans out to company database, LinkedIn company (domain lookup), Crunchbase (from the resolved permalink), Trustpilot, technology and whois; merges one profile per domain with per-source credits and errors, tolerating partial failures; stored locally | none |
| 3 | Credit estimate | piloterr-pp-cli cost | hand-code | 9/10 | Per-endpoint credit table from the spec times the inputs, minus inputs already cached locally; --balance compares with remaining credits from the free usage call | Use this command to estimate credits before running a command or batch. Do NOT use this command to report credits already spent; use 'history' instead. |
| 4 | SERP rank tracking | piloterr-pp-cli serp track | hand-code | 8/10 | Snapshots ranked organic URLs per query, gl, hl and date and diffs against the previous snapshot (moved, new, dropped); --domain highlights one site | Use this command to record a query's ranked results and compare them with the previous snapshot. Do NOT use this command to download the ranked pages; use 'serp pages' instead. |
| 5 | SERP to pages pipeline | piloterr-pp-cli serp pages | hand-code | 8/10 | Google search, top N organic URLs, each through the fetch escalation ladder; one record per result with rank, URL, title, rung, credits and HTML | Use this command to turn a search query into fetched page contents. Do NOT use this command to compare rankings over time; use 'serp track' instead. For URLs you already have, use 'fetch'. |
| 6 | Product price tracking | piloterr-pp-cli price track | hand-code | 7/10 | Amazon product (plus offers) or Walmart/eBay product snapshot stored locally and diffed against the previous one (price, buy-box seller, availability, rating); --history prints the series | none |
| 7 | Request history and replay | piloterr-pp-cli history | hand-code | 7/10 | Local request log (endpoint, params hash, status, credits, cache hit): spend per endpoint and day, offline replay of cached responses | Use this command to list or replay requests this CLI already made and what they cost. Do NOT use this command to estimate the cost of future calls; use 'cost' instead. |

No stubs. Killed candidates and personas: see the novel-features brainstorm file in this research folder.
