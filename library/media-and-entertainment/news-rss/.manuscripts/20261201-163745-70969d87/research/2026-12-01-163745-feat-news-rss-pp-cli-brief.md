# news-rss CLI Brief

## API Identity
- Domain: Keyless mainstream news, trade press, newsletter, Substack, and engineering blog aggregation over public RSS and Atom feeds
- Users:
  - AI research agents and skill pipelines (e.g. `last30days` research runs) that need mainstream editorial coverage alongside Reddit, X, and HN chatter without requiring Brave/Exa/NewsAPI keys
  - Solo developers, founders, and market analysts who run daily or weekly topic sweeps across mainstream press, tech trades, Substacks, and engineering blogs from the terminal or cron jobs
  - Power RSS readers and ops/security monitors who maintain OPML subscription lists and want fast local SQLite + FTS5 search across weeks of articles without hosting a web reader
- Data profile: High-velocity public RSS 2.0 and Atom XML feeds returning structured story items (headline, canonical/wrapper link, publisher name and domain, publication date, multi-outlet story clusters, and 1-2 sentence summaries or full-text `content:encoded` bodies up to 1.1 MB per feed)
- Homepage: https://news.google.com (primary public RSS search and topic headline surface, live-verified HTTP 200 on 2026-12-01)
- Data sources:
  1. Google News RSS (https://news.google.com/rss/search and https://news.google.com/rss — live-verified HTTP 200, 56-640ms, up to 100 items per search with native `when:Nd` recency operator and `<ol><li>` multi-outlet clusters on Top Stories and Topic feeds)
  2. Bing News RSS (https://www.bing.com/news/search?format=rss — live-verified HTTP 200, 225-343ms, 10-12 items per query with 1-2 sentence descriptions and direct unwrapped canonical publisher URLs inside `?url=`, requires strict client-side date filtering and syndication demotion)
  3. Curated OPML & User RSS/Atom Feeds (live-verified HTTP 200 across 6 bundled packs: `mainstream-news`, `tech-ai`, `newsletters-substacks`, `security`, `sports-entertainment`, `filings-releases`, plus Memeorandum and Mediagazer RSS and arbitrary user OPML/feed URL imports; SEC EDGAR 8-K Atom requires a compliant `AppName contact@domain` User-Agent header)

## Reachability Risk
- Low — all three data sources are public, keyless HTTP 200 XML endpoints live-verified on 2026-12-01 without cookies, API keys, or bot challenges.
- Known edge cases from ecosystem issues and live probing:
  - `kotartemiy/pygooglenews` (1,393 stars) has open issues for RSS date parsing edge cases (#47, #34), stale Python packaging (#54), and inability to combine topic + search filters (#41) or subsections (#37).
  - Google News `<link>` values are `news.google.com/rss/articles/CBMi...` JavaScript-redirect wrapper URLs (plain HTTP GET returns 200 HTML, not 302). Direct canonical URLs come from `<source url="https://...">` (publisher root), Bing News `?url=` unwrapping, and curated/OPML feeds.
  - Google News timestamps older than ~7 days round to `08:00:00 GMT` (treat as `YYYY-MM-DD` precision), and search results are relevance-ordered rather than chronological.
  - Bing News RSS ignores server-side recency windows and returned 2017/2023 items on quiet queries (`Beeper iMessage`, `Tom Hulme`), and favors `msn.com` and stock-clickbait syndicators (`247wallst.com`, `kalkinemedia.com`). Strict client-side date enforcement and syndication demotion are required.
  - Full-text Substack, Axios, OpenAI, and Cloudflare RSS feeds range from 330 KB to 1.1 MB; a 200 KB read cap truncates mid-CDATA. Streaming XML parsing with a 4 MiB cap and XXE/SSRF protection is required.
  - Excluded broken feeds during probing: GlobeNewswire Tech RSS (403), GDELT Doc API (8.2s TLS timeout), Anthropic `/rss.xml` (404), Substack `/api/v1/post/search` (empty 0 bytes), Nature News RSS (0 items).

## Top Workflows
1. Topic news sweep ("what actually happened in mainstream press over the last N days"): Query Google News RSS (`when:Nd`) merged with Bing News RSS (summaries + direct URLs) and synced local OPML/pack articles, deduplicated across sources with per-publisher caps (max 2-3 per domain), evergreen blocklist (`britannica.com`, `wikipedia.org`), and strict date-window enforcement.
2. Morning mainstream front-page briefing ("what are the biggest multi-outlet stories right now"): Pull Google News Top Stories or a Topic feed (`WORLD`, `BUSINESS`, `TECHNOLOGY`, `SPORTS`, `ENTERTAINMENT`, `SCIENCE`), parse the `<ol><li>` multi-outlet clusters to rank stories by independent outlet count (corroboration score), and cross-check with Memeorandum / Mediagazer.
3. OPML and newsletter pack sync + local full-text search: Subscribe to one or more of the 6 bundled curated packs (`mainstream-news`, `tech-ai`, `newsletters-substacks`, `security`, `sports-entertainment`, `filings-releases`) or import a personal OPML file / Substack URL, sync incrementally with `ETag` and `If-Modified-Since` conditional GETs into local SQLite + FTS5, and run instant offline queries across full-text newsletter bodies (`content:encoded`).
4. Agent-ready structured news grounding: Pipe `--json` or `--agent --select` outputs from `search` or `top` into downstream research skills (such as `last30days`) or cron digests with clean canonical publisher attribution, deduplicated titles (stripping Google's trailing ` - Publisher Name`), and freshness metadata.
5. Publisher / beat monitoring: Filter searches by `site:substack.com`, `site:reuters.com`, or specific subscribed packs and diff newly arrived stories since the previous sync cursor.

## Table Stakes
- Topic search with recency window (`--days`), locale (`--lang`, `--country`), and result limit (`ranahaani/GNews` 1,017 stars; `kotartemiy/pygooglenews` 1,393 stars; `ccw7463/google-rss-mcp`)
- Top headlines and section/topic browsing (`WORLD`, `BUSINESS`, `TECHNOLOGY`, `SPORTS`, `ENTERTAINMENT`, `SCIENCE`) (`GNews`, `pygooglenews`, `ChanMeng666/server-google-news`)
- OPML import/export and custom RSS/Atom feed subscription management (`newsboat/newsboat` 3,957 stars; `miniflux/v2` 9,995 stars; `max1ab/rss-news`)
- Local SQLite persistence with unread/synced state and fast full-text search (`miniflux/v2`, `newsboat`, `max1ab/rss-news`, `GaryRogers/rss-reader-mcp`)
- Clean URL extraction (unwrapping Bing `?url=` redirects and resolving publisher domains from `<source url>`) and structured JSON output (`moltrus/google-news-mcp`, `WebCrawlerAPI/google-news-go`)
- Conditional HTTP fetching (`ETag` / `If-Modified-Since`) and resilient RSS 2.0 + Atom parsing (`mmcdole/gofeed` 2,888 stars, `miniflux/v2`)

## Data Layer
- Primary entities:
  - `articles`: normalized stories from Google News, Bing News, and synced OPML/pack feeds (`id`, `title`, `clean_title`, `url`, `canonical_url`, `publisher`, `publisher_domain`, `source`, `topic`, `published_at`, `published_date`, `summary`, `content`, `cluster_count`, `cluster_outlets`, `pack`, `fetched_at`)
  - `feeds`: subscribed RSS/Atom feeds from bundled packs or user OPML/URLs (`id`, `name`, `url`, `pack`, `category`, `etag`, `last_modified`, `last_synced_at`, `last_status`, `item_count`, `enabled`, `user_agent`)
  - `clusters`: multi-outlet story clusters extracted from Google News Top Stories and Topic feeds (`id`, `headline`, `topic`, `outlet_count`, `outlets_json`, `lead_url`, `published_at`)
- Sync cursor: Per-feed `etag`, `last_modified`, and `last_synced_at` timestamps in the `feeds` table for conditional GETs (304 Not Modified skips XML reparsing) plus content-hash / normalized-title deduplication keys in `articles`.
- FTS/search: SQLite FTS5 virtual table indexing `clean_title`, `summary`, `content`, `publisher`, and `pack` for millisecond offline searches across thousands of synced newsletter and editorial articles.

## User Vision
- Originated from Matt's `/ce-plan` investigation into filling `last30days-skill`'s mainstream news gap when keyless web search fails or misses big editorial stories.
- Live backtesting across 13 real saved `last30days` runs and a 10-topic Google-vs-Bing comparison proved that combining Google News RSS (primary: 4-5x deeper coverage, native `when:Nd`, multi-outlet clusters) + Bing News RSS (secondary: real 1-2 sentence summaries, direct unwrapped publisher URLs, same-day breaking updates, and free failover) + curated OPML packs (full-text Substacks and engineering blogs) dramatically outperforms any single feed.
- Backtesting also proved 4 mandatory guardrails that must ship built-in from day one:
  1. Per-publisher cap (default max 3 items per publisher domain) to stop SEO farms (e.g., Hostinger flooded 20/55 hits on `OpenClaw`).
  2. Evergreen reference domain blocklist (`britannica.com`, `wikipedia.org`).
  3. Strict client-side date-window filtering (`--days N`) plus demotion of syndication/clickbait domains (`msn.com`, `247wallst.com`, `kalkinemedia.com`) below primary publishers.
  4. 4 MiB streaming XML parser with `<!DOCTYPE`/`<!ENTITY` XXE rejection, HTTPS public-host SSRF protection, `O_NOFOLLOW` OPML reads, and compliant User-Agent handling for SEC EDGAR.
- Build as a standalone Printing Press Go CLI (`news-rss-pp-cli`) first so both direct terminal/MCP users and downstream skills (like `last30days`) can bundle or invoke a single zero-key binary.

## Source Priority
- Primary: `google-news-rss` — public RSS/XML contract (live-verified HTTP 200) — auth: free/keyless
- Secondary: `bing-news-rss` — public RSS/XML contract (live-verified HTTP 200) — auth: free/keyless
- Tertiary: `curated-opml-rss` — public RSS/Atom feeds across 6 bundled packs + user OPML/URL imports (live-verified HTTP 200) — auth: free/keyless
- Economics: All three sources are 100% free and keyless with zero API keys, zero accounts, and zero browser sessions required.
- Inversion risk: Curated OPML packs have 27+ individual feed URLs whereas Google News RSS has 3 URL patterns; do NOT let the larger pack catalog demote Google News RSS from the primary `search` and `top` headline path. Google News leads `search` and `top`; Bing News enriches summaries, direct URLs, same-day hits, and failover; curated/user OPML packs power local `feeds` / `sync` / FTS5 depth and opt-in enrichment.

## Product Thesis
- Name: `news-rss-pp-cli` (`news-rss`)
- Why it should exist: Existing Python wrappers (`GNews`, `pygooglenews`) are single-source, headline-only, unmaintained, and dump raw SEO spam and wrapper links without local caching; standalone RSS readers (`newsboat`, `miniflux`) cannot search arbitrary topics across mainstream press on demand. `news-rss-pp-cli` unifies Google News RSS, Bing News RSS, and curated/user OPML feeds into one fast, keyless Go binary with built-in anti-spam guardrails, multi-outlet corroboration scoring, conditional-GET SQLite + FTS5 caching, and agent-first JSON/MCP output.

## Build Priorities
1. Core multi-source search (`search`) merging Google News RSS (`when:Nd`) + Bing News RSS (summaries + direct URLs + failover) + optional local FTS5 pack hits, with cross-source title dedup, strict client-side date filtering, per-publisher cap, evergreen blocklist, and syndication demotion.
2. Mainstream front-page & topic cluster briefing (`top`) parsing Google News Top Stories and Topic `<ol><li>` clusters to surface multi-outlet corroboration counts alongside Memeorandum/Mediagazer signals.
3. Local RSS/OPML subscription engine (`feeds` / `sources` / `sync`) shipping the 6 verified curated packs, OPML import/export, conditional GETs (`ETag`/`If-Modified-Since`), SSRF/XXE-hardened 4 MiB streaming XML parser, and SQLite FTS5 indexing.
4. High-leverage transcendence commands surfaced by the novel-features audit (built cleanly on the real aggregator + local SQLite data layer).

## Live-Verified Feed URLs and Observed Guardrail Domains (2026-12-01)

### Bundled Curated OPML Pack Feeds (All Live-Verified HTTP 200)
- https://feeds.bbci.co.uk/news/world/rss.xml
- https://rss.nytimes.com/services/xml/rss/nyt/HomePage.xml
- https://rss.nytimes.com/services/xml/rss/nyt/Business.xml
- https://feeds.npr.org/1001/rss.xml
- https://www.theguardian.com/world/rss
- https://www.cnbc.com/id/100003114/device/rss/rss.html
- https://api.axios.com/feed/
- https://rss.nytimes.com/services/xml/rss/nyt/Technology.xml
- https://feeds.content.dowjones.io/public/rss/RSSWSJD
- https://www.ft.com/technology?format=rss
- https://feeds.bbci.co.uk/news/technology/rss.xml
- https://www.theguardian.com/uk/technology/rss
- https://techcrunch.com/feed/
- https://www.theverge.com/rss/index.xml
- https://feeds.arstechnica.com/arstechnica/index
- https://www.wired.com/feed/rss
- https://www.404media.co/rss/
- https://www.theregister.com/headlines.atom
- https://lobste.rs/rss
- https://openai.com/news/rss.xml
- https://deepmind.google/blog/rss.xml
- https://blog.cloudflare.com/rss/
- https://simonwillison.net/atom/everything/
- https://stratechery.com/feed/
- https://www.semianalysis.com/feed
- https://newsletter.pragmaticengineer.com/feed
- https://www.oneusefulthing.org/feed
- https://www.bleepingcomputer.com/feed/
- https://krebsonsecurity.com/feed/
- https://www.espn.com/espn/rss/news
- https://variety.com/feed/
- https://www.hollywoodreporter.com/feed/
- https://www.prnewswire.com/rss/news-releases-list.rss
- https://www.sec.gov/cgi-bin/browse-edgar?action=getcurrent&type=8-K&company=&dateb=&owner=include&start=0&count=20&output=atom
- https://sec.gov/
- https://www.memeorandum.com/feed.xml
- https://www.mediagazer.com/feed.xml

### Observed Evergreen Blocklist and Syndication Demotion Domains (13-Run Backtest)
- https://britannica.com
- https://wikipedia.org
- https://en.wikipedia.org
- https://merriam-webster.com
- https://msn.com
- https://247wallst.com
- https://kalkinemedia.com
- https://finance.yahoo.com
- https://news.yahoo.com
- https://yahoo.com
- https://aol.com
- https://benzinga.com
- https://insidermonkey.com
- https://tipranks.com
