# CaptureKit CLI Brief

## API Identity
- Domain: web capture. One REST API that turns a public URL into a rendered screenshot (PNG/JPEG/WebP) or PDF, structured page content (metadata, internal/external/social links, optional HTML/Markdown/sitemap), an AI page analysis (summary, value proposition, features, categories, use cases, contact signals), or raw HTML through a fast non-rendering crawler.
- Users: developers and agents that need link previews and thumbnails, visual QA and regression evidence, SEO and content monitoring, web archiving, lead enrichment from websites, and page-to-Markdown for LLM pipelines, without running headless Chrome themselves.
- Data profile: low-cardinality account data (usage, credits, quotas, rate limits), binary capture outputs (images/PDF), wide JSON page documents (content, analyze), optional async jobs (id, status, progress, result).
- Homepage: https://capturekit.dev (docs https://docs.capturekit.dev, dashboard https://app.capturekit.dev, playground https://playground.capturekit.dev, status https://status.capturekit.dev; part of the webapi group, see capturekit.dev/blog/capturekit-becoming-part-webapi).

## Reachability Risk
- None. Official documented API with an OpenAPI 3.1 spec (webapi-sdk `_generator/openapi/capturekit.json`, also served at app.capturekit.dev/openapi). Server https://api.capturekit.dev. Auth: `x-api-key` header (securityScheme ApiKeyAuth). The spec declares the scheme but no top-level `security` requirement, so the research copy adds `security: [{ApiKeyAuth: []}]` (stats/usage/jobs included). Env var: CAPTUREKIT_API_KEY (same as the official Node CLI @capturekitdev/cli, MCP server and SDKs).
- `/v1/stats` is enabled per account: HTTP 403 means "contact support to activate it". Treat it as a feature gate.
- 401 also covers rate limiting ("Rate limit exceeded..." message): the CLI must not tell users their key is bad when the message says rate limit.
- Server-side limit of about 60 s per synchronous call (SDK docs); `is_async=true` turns any call into a job polled free on `GET /v1/jobs/{id}`.
- Probe-safe endpoint: `GET /v1/usage` (free, account-scoped).

## API surface (6 paths, 11 operations)
- `GET|POST /v1/capture?url=`: 1 credit; binary image/PDF answer. Params: format (png default, jpeg, jpg, webp, pdf), device (18 phone/tablet presets), full_page, full_page_scroll(+_duration ms), viewport_width/height (1280x1024), scale_factor, image_quality, selector (element capture), remove_selectors, remove_cookie_banners, remove_ads, block_resources (enum list), block_urls, delay (s), wait_until (domcontentloaded|load|networkidle0|networkidle2), wait_for_selector, proxy, cache + cache_ttl (default 30 days), S3 upload (s3_access_key_id, s3_secret_key, s3_bucket, s3_object_key, s3_region, storage_endpoint, s3_url=true returns the S3 URL instead of bytes).
- `GET|POST /v1/content?url=`: 1 credit; JSON {data.metadata{title,description,favicon,ogImage}, data.links{internal,external,social}} plus include_html / include_markdown / include_sitemap / use_defuddle; same page-prep params as capture (remove_*, block_*, delay, wait_*, proxy, cache).
- `GET|POST /v1/analyze?url=`: 1 credit; JSON {data.summary, valueProposition, targetAudience, keyFeatures[], categories[], useCases[], emails[], phoneNumbers[]}; custom_prompt, custom_response (extra AI fields), proxy, cache.
- `GET|POST /v1/website/crawler?query=`: 1 credit; raw HTML or JSON from a non-rendering request; allow_redirects, return_page_source.
- `GET /v1/jobs/{id}`: free poll; status Queued | Running | CompletedJob | Error | NotFound | BadRequest; progress 0-100; result.
- `GET /v1/usage`: credits, subscription, packs, api_key quotas, rate limits, renewal date. `GET /v1/stats?engine=&path=`: last-hour health.
- Shared params on every billable endpoint: `fields` (dot-notation projection), `is_async` (202 + job_id), `soft_fail` (200 with `error` in body).
- Errors `{ "error": "..." }`: 400, 401 (bad key or rate limit), 402 (out of credits), 403 (stats gate), 404 (job), 500.
- GET and POST variants take the same parameters; the CLI exposes one GET-backed command per endpoint, so the POST duplicates are dropped from the research spec.

## Top Workflows
1. "Screenshot this URL to a file": capture with device/viewport/full-page/format options straight to a named local file, optionally element-only (`selector`), with cookie banners and ads removed.
2. Batch thumbnails/archives: screenshot a list of URLs (file or stdin) with bounded concurrency, deterministic filenames, resume, and a manifest (URL -> file, sha256, size, format, timestamp).
3. Page to data: content (metadata, links, Markdown) for indexing or LLM ingestion; analyze for lead enrichment and categorization, across a URL list.
4. Visual monitoring: re-capture the same URL over time and detect when it changed (pixel/hash diff against the last capture), keep a local history of captures.
5. Account hygiene: credits left, renewal date, quotas, engine health before a large batch.

## Table Stakes
- Every endpoint as a typed command (capture, content, analyze, website crawler, jobs, usage, stats) with flags named after API params; `--json`, `--fields`, `--soft-fail`, `--is-async`.
- Binary output to a file (`-o`), never to a TTY; stdout pipe with `-o -`.
- Async: wait for a job with progress and timeout.
- Retries with backoff on 429/5xx; clear exit codes and hints for 401 (bad key vs rate limit), 402 (credits), 403 (stats gate).
- Competitors: the official @capturekitdev/cli (Node, thin endpoint mirror + `request`; saves files with -o; no batch, no wait, no history, no diff), capturekit-mcp, SDK batch()/wait_for_job() helpers; outside the brand: shot-scraper (Playwright, local browser, YAML multi-shot), capture-website-cli (Puppeteer, local), ScreenshotOne/Urlbox/ApiFlash APIs (no CLI of note).

## Data Layer
- Primary entities: captures (url, canonical options hash, format, device, file path, bytes, sha256, width/height when known, created_at, cache flag), page documents (content and analyze JSON per URL with timestamp), jobs (id, endpoint, args, status, progress, result), usage snapshots.
- Sync cursor: none server-side (no list endpoints). The local store records what this CLI requested, so history, dedup, diff and manifest work offline.
- FTS/search: page titles, descriptions, summaries, categories and URLs from content/analyze results.

## User Vision
- The user owns CaptureKit and submits it to every channel; the CLI must mirror the quality bar of the merged HuntAPI (#2531) and Autom (#2471) CLIs. Live tests are run by the user with their own key (CAPTUREKIT_API_KEY); the agent never reads the keys file. Captures cost credits, so the live matrix keeps billable calls to one per endpoint and workflows capped.

## Product Thesis
- Name: capturekit-pp-cli ("CaptureKit")
- Why it should exist: one Go binary from URL(s) to screenshots, PDFs, Markdown and AI page insights on disk, with batch + resume + manifest, visual change detection over time, credit guard and a local searchable history. No local Chrome, no Node runtime, and agent-native output plus an MCP surface.

## Build Priorities
1. Endpoint mirror: capture (binary to file), content, analyze, crawler, jobs, usage, stats.
2. `shot` (or capture `-o` default naming): screenshot one URL to a file with sane naming, reuse an identical recent capture from the local store instead of spending a credit.
3. `batch`: many URLs, any endpoint (capture/content/analyze), concurrency, resume, credit guard, manifest.
4. `diff`/`watch`: re-capture and compare with the previous capture of the same URL+options (hash and pixel-difference ratio for PNG/JPEG).
5. `wait` for async jobs; `history` / `search` over local captures and page documents; `credits` summary.

## Example URLs (spec and docs examples)
- https://capturekit.dev (content example), https://tailwindcss.com (analyze example), https://www.amazon.com/s?k=pokemon (capture example).

## Reachability Gate
- Decision: PASS
- Evidence: `GET https://api.capturekit.dev/v1/usage` without a key answered 401 `{"error":"Invalid API Key"}` (JSON, no bot protection). The key stays with the user, who runs the live matrix.
