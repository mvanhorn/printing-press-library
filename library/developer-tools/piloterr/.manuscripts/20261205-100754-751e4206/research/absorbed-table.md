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
