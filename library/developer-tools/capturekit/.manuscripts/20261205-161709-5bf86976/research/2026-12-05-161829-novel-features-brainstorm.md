## Customer model

**Maya, front-end lead running release visual QA (agency shipping marketing sites)**
- Today: screenshots key pages by hand in DevTools device mode, or uses shot-scraper / capture-website-cli whose local Chromium breaks in CI. The official @capturekitdev/cli saves one file per call: no batch, no history, no diff. Cannot answer "did /pricing change between yesterday's build and today's?"
- Weekly ritual: on release day, screenshot 10-30 key URLs across 3-4 device presets, cookie banners and ads removed, compare with the previous release.
- Frustration: comparing by eye, with no record of the last capture of the same URL and options.

**Théo, SEO and growth ops (own landing pages plus ~20 competitor pages)**
- Today: spreadsheet of competitor URLs, Monday manual check of title, meta description, og:image, nav/footer links.
- Weekly ritual: Monday sweep: did metadata change, did links appear/disappear, does the page look different.
- Frustration: CaptureKit content is one moment only; no history endpoints, so "what changed since last week" needs a store.

**Priya, AI engineer feeding web pages into a RAG/agent pipeline**
- Today: Python calling /v1/content?include_markdown=true&use_defuddle=true (or the LangChain/CrewAI/Haystack/Dify tools), JSON to S3, post-processing to Markdown; re-runs spend credits on unchanged pages.
- Weekly ritual: refresh a corpus of a few hundred URLs as clean Markdown with provenance, re-index only what changed.
- Frustration: paying and re-indexing unchanged pages; hand-built front matter.

**Karim, sales ops doing lead enrichment from company websites**
- Today: runs /v1/analyze one by one through Pipedream or Zaps, copies summary/categories/emails/phones into the CRM by hand.
- Weekly ritual: enrich 50-200 new prospect domains, one row per contact signal into a CSV, watching credits.
- Frustration: flattening emails[]/phoneNumbers[] into CRM rows; knowing the batch's credit burn against what is left.

## Candidates (pre-cut)

Sources: (a) persona-driven, (b) service-specific content patterns, (c) cross-entity local queries, (e) user briefing. No Codebase Intelligence section, so no (f).

1. Smart shot, `shot <url> [-o file]`: deterministic naming, reuse of an identical capture younger than --max-age (no credit). Maya. (a)(e). Keep.
2. Visual diff, `diff <url>`: re-capture with stored options, sha256 then pixel-difference ratio, --diff-out, --fail-on-change/--threshold, --data-source local compares last two captures. Maya, Théo. (a)(b). Keep.
3. Watch loop, `watch <url> --every 1h`. Théo. (a). Kill: scope creep (persistent process); cron + diff.
4. Page content drift, `page-diff <url>`: content vs last stored document, metadata changes and link set changes. Théo, Priya. (b)(c). Keep.
5. Markdown corpus, `markdown <url...> --dir corpus/`: include_markdown+use_defuddle, YAML front matter, skip rewrite on unchanged hash; args/file/stdin. Priya. (a)(b). Keep.
6. Lead rows, `leads [--domain d] [--since 30d]`: flatten stored analyze docs into one row per contact signal, --missing gap list. Karim. (a)(c). Keep.
7. Credit spend ledger, `spend [--by endpoint|day|domain]`: local ledger of billable calls + live usage, runway projection. Karim, Maya. (a)(e). Keep.
8. Credits summary, `credits`. Karim. (e). Kill: thin rename of usage --select.
9. Device matrix, `matrix <url> --devices ... [--viewports ...]`: fan-out, dated folder, manifest, capture reuse. Maya. (a)(b). Keep.
10. Contact-sheet gallery, `gallery --since 7d`. Maya. (a). Kill: application-shaped, not verifiable in dogfood.
11. Capture history, `history <url|host>`: timeline of captures, documents, change events; --older-than. Théo, Maya. (c). Keep.
12. Stale list, `stale --older-than 7d`. Priya. (c). Kill: a filter of history (and `stale` is a reserved framework name).
13. Site crawl, `crawl <url> --depth 2`. Priya. (b). Kill: scope creep and unbounded credit burn.
14. Link checker, `linkcheck <url>`. Théo. (b). Kill: requests third-party hosts outside the API.
15. Link preview card, `preview <url>`. (b). Kill: content --select data.metadata covers it.
16. Archive bundle, `archive <url>`. (b). Kill: shot --format pdf + markdown + batch manifest cover it.

## Survivors and kills

### Survivors

| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|------------------|
| 1 | Visual change detection | diff <url> [--threshold 0.01] [--fail-on-change] [--diff-out d.png] | 9/10 | hand-code | GET /v1/capture with the stored options of the URL's last capture + captures table and stored file: sha256 equality then pixel-difference ratio (Go image decode PNG/JPEG, x/image/webp). auto: local compares the last two stored captures. | Brief workflow 4 and priority 4; official CLI has no history/diff | Use this command to check whether a page LOOKS different from its last screenshot (pixels and image hash). Do NOT use this command for changes in title, description, og:image or links; use 'page-diff' instead. Do NOT use it just to save a screenshot; use 'shot' instead. |
| 2 | Credit-reusing single shot | shot <url> [-o file] [--max-age 24h] | 9/10 | hand-code | Canonical options hash, lookup of an identical capture younger than --max-age (copy file), else one GET /v1/capture recorded in captures. auto. | Brief priority 2, workflow 1, User Vision | Use this command to save a screenshot or PDF of ONE URL to a file with automatic naming and reuse of an identical recent capture. Do NOT use this command for many URLs; use 'batch' instead. Do NOT use it for several devices of one URL; use 'matrix' instead. Do NOT use it to detect changes; use 'diff' instead. |
| 3 | Markdown corpus writer | markdown <url...> --dir corpus/ [--force] | 8/10 | hand-code | GET /v1/content include_markdown+use_defuddle per URL, writes <host>/<path>.md with YAML front matter, skips unchanged sha256. live. | Brief users (page-to-Markdown for LLM pipelines), workflow 3 | Use this command to turn one or more URLs into Markdown files on disk for LLM or RAG ingestion. Do NOT use this command for the raw metadata and links JSON of a page; use 'content' instead. Do NOT use it to detect metadata or link changes; use 'page-diff' instead. |
| 4 | Page content drift | page-diff <url> | 8/10 | hand-code | GET /v1/content vs last stored document: metadata fields changed, internal/external/social links added/removed; stores document and change event. auto: local compares last two. | Brief users (SEO, monitoring), data layer | Use this command to see what changed in a page's title, description, favicon, og:image or links since the last fetch. Do NOT use this command for visual or pixel changes; use 'diff' instead. Do NOT use it to export page text; use 'markdown' instead. |
| 5 | Device and viewport matrix | matrix <url> --devices <csv> [--viewports WxH,...] [--format png] | 8/10 | hand-code | Fan-out of GET /v1/capture over devices/viewports with bounded concurrency into <dir>/<date>/, reuse of identical captures, manifest. live. | 18 device presets, workflow 1, shot-scraper multi-shot | Use this command to screenshot ONE URL across several device presets or viewports at once. Do NOT use this command for many different URLs; use 'batch' instead. Do NOT use it for a single screenshot; use 'shot' instead. |
| 6 | Lead rows from analyses | leads [--domain d] [--since 30d] [--missing urls.txt] | 7/10 | hand-code | Reads stored analyze documents, flattens emails[]/phoneNumbers[] into deduplicated rows with domain, categories, analyzed_at; --missing lists unanalyzed inputs. local, drain-first. | Brief users (lead enrichment), workflow 3 | Use this command to export contact signals (emails, phone numbers) and categories from pages already analyzed, one row per contact. Do NOT use this command to analyze a new URL; use 'analyze' or 'batch' instead. Do NOT use it to browse what was fetched for a site; use 'history' instead. |
| 7 | Local capture timeline | history <url|host> [--older-than 7d] | 7/10 | hand-code | Joins captures, page documents and change events for a URL or host; --older-than lists URLs due for refresh. local, drain-first. | Brief priority 5, data layer | Use this command to list everything recorded locally for one URL or host over time (captures, content and analyze fetches, detected changes). Do NOT use this command for contact rows from analyses; use 'leads' instead. Do NOT use it for credit totals; use 'spend' instead. |
| 8 | Credit spend and runway | spend [--by endpoint|day|domain] [--since 30d] | 6/10 | hand-code | Aggregates a local ledger written on every billable call + live GET /v1/usage remaining and renewal date, burn-rate projection. auto: local skips usage. | Brief workflow 5, User Vision | Use this command to see how many credits this CLI spent, grouped by endpoint, day or domain, and whether the remaining balance lasts until renewal. Do NOT use this command for the raw account record (subscription, packs, rate limits); use 'usage' instead. |

### Killed candidates

| Feature | Kill reason | Closest surviving sibling |
|---------|-------------|---------------------------|
| watch | Scope creep: persistent background process; cron + diff | diff |
| credits | Thin rename of usage --select credits | spend |
| gallery | Application-shaped HTML, only checkable by eye | matrix |
| stale | Filter over the same rows; folded into history --older-than | history |
| crawl | Scope creep and unbounded credit burn | markdown |
| linkcheck | Requests third-party hosts outside the CaptureKit API | page-diff |
| preview | content --select data.metadata covers it | page-diff |
| archive | Bundles three existing calls; shot --format pdf + markdown + batch manifest | shot |
