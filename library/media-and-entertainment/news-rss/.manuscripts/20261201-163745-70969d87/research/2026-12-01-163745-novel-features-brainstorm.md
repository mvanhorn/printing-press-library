# Novel Features Brainstorm Audit Trail (news-rss-pp-cli)

## Customer model

### Persona 1: Maya, Automated Research Pipeline Maintainer

Today (without this CLI): Maya maintains automated topic-research pipelines (like `last30days`) that combine Reddit, X, and Hacker News chatter with mainstream press coverage without paid Brave, Exa, or NewsAPI keys. Today her scripts shell out to single-source Google News RSS wrappers (`pygooglenews` or ad-hoc curl/XML parsers) one query at a time. She inspects messy logs to see why a sweep got flooded by SEO farms (such as Hostinger taking 20 of 55 hits), returned stale 2017/2023 Bing items, or emitted `news.google.com/rss/articles/CBMi...` wrapper links without summaries. She cannot batch 5-10 related entity queries into one deduplicated payload or mechanically check whether a social-media rumor actually crossed into independent mainstream press.

Weekly ritual: Multiple times per week, both interactively and inside scheduled skill pipelines, she runs 7-30 day mainstream news sweeps across emerging AI, startup, and industry topics, outputting structured JSON to ground downstream research dossiers alongside social signals.

Frustration: Running separate single-query searches duplicates cross-matching stories, multiplies per-publisher SEO spam across related queries, and forces manual checking to separate single-blog noise and syndication echoes (`msn.com`, `247wallst.com`) from genuine multi-outlet mainstream corroboration.

### Persona 2: Devon, Solo Founder and Market Beat Analyst

Today (without this CLI): Every morning Devon opens Google News, Memeorandum, Mediagazer, SEC EDGAR 8-K filings, and a dozen Substack emails to separate real multi-outlet stories from single-source hype. For his tracked competitors and market beats, he re-runs saved searches and manually sorts dates in his head because Google News RSS returns results in relevance order instead of chronologically and rounds timestamps older than 7 days to `08:00:00 GMT`. He has no persistent record of which stories he already saw yesterday.

Weekly ritual: A daily 10-minute morning terminal/cron check for major corroborated stories and new hits on his 5-8 tracked beats (`site:reuters.com`, `site:substack.com`, company queries, and `filings-releases`/`tech-ai` packs), followed by a Friday review of how coverage volume shifted over the week for key topics.

Frustration: Turning scattered relevance-ordered search hits into a true chronological progression with spike detection is tedious, and re-running the same beat queries every morning forces him to re-read yesterday's headlines instead of seeing only newly arrived stories since his last check.

### Persona 3: Priya, Power RSS Reader and Security/Ops Monitor

Today (without this CLI): Priya maintains an OPML list of 60+ security advisories, engineering blogs, Substacks, and trade feeds in `newsboat` without wanting to host a web RSS reader. She keeps separate browser tabs open for mainstream press. When an incident or CVE drops, she searches locally and checks manually whether multiple independent blogs or mainstream outlets picked it up. When a feed silently starts returning 404/403, returns 0 items, or turns into a 50-post/day firehose, she only discovers it weeks later when her unread count explodes or an important source goes quiet.

Weekly ritual: Running scheduled incremental `sync` jobs across bundled packs (`security`, `tech-ai`, `newsletters-substacks`, `filings-releases`) and imported OPML feeds, triaging unread full-text articles in her terminal, spotting cross-feed story convergence, and pruning dead or noisy feeds every weekend.

Frustration: Auditing OPML feed health, staleness, and unread noise takes manual inspection, reading 330 KB - 1.1 MB full-text `content:encoded` Substack/engineering posts from raw XML or SQLite requires leaving the terminal, and she has no fast way to see which stories are echoing across multiple independent feeds or crossing from niche packs into mainstream press clusters.

## Candidates (pre-cut)

1. Corroboration scorer (`corroborate "<query>"`) — Source: (e), (b) — Keep
2. Multi-query batch research sweep (`sweep "<q1>" "<q2>"`) — Source: (e), (a) — Keep
3. Chronological story timeline and velocity (`timeline "<query>"`) — Source: (b) — Keep
4. Saved beat watchlists with incremental diff (`watch [add|list|remove|run]`) — Source: (a) — Keep
5. Cross-feed and pack-to-mainstream convergence (`overlap`) — Source: (c) — Keep
6. Feed portfolio health, staleness, and noise audit (`audit`) — Source: (c) — Keep
7. Offline full-text newsletter reader and link extractor (`read <article-id>`) — Source: (b) — Keep
8. Unified morning front-page and pack briefing (`brief`) — Source: (a) — Cut in Pass 3
9. Side-by-side entity coverage comparison (`compare`) — Source: (a) — Cut in Pass 3
10. Since-last-sync pack article delta (`delta`) — Source: (c) — Cut in Pass 3
11. Publisher domain quality and volume profiler (`publishers`) — Source: (c) — Cut in Pass 3
12. Most-cited outbound URLs across newsletters (`citations`) — Source: (b) — Cut in Pass 3
13. SEC EDGAR 8-K and corporate filings radar (`filings`) — Source: (b) — Cut in Pass 3
14. AI topic news summarizer (`summarize`) — Source: (a) — Killed inline (LLM dependency)

## Survivors and kills

### Survivors

| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|------------------|
| 1 | Multi-outlet corroboration scorer | corroborate "<query>" | 10/10 | hand-code | This uses live Google News RSS (`when:Nd` and `<ol><li>` clusters), Bing News RSS (`?url=` canonical domains), Memeorandum/Mediagazer, and optional local SQLite `articles`/`clusters` to count independent non-syndicated publishers and emit a deterministic corroboration verdict (`uncorroborated`, `single-source`, `multi-outlet`, `front-page`) with no external dependencies. | Persona: Maya, Devon. Domain Fit 3, User Pain 3, Build Feasibility 2, Research Backing 2. User Vision 13-run `last30days` backtest proved syndication/clickbait spam (`msn.com`, `247wallst.com`) distorts raw search; Brief Workflow #2 and Product Thesis call out multi-outlet corroboration scoring missing from `GNews`/`pygooglenews`. | Use this command to verify how many independent mainstream outlets corroborate a specific topic, claim, or rumor. Do NOT use this command for general article discovery (use 'news' instead) or multi-query batch sweeps (use 'sweep' instead). |
| 2 | Multi-query batch research sweep | sweep "<q1>" "<q2>" | 10/10 | hand-code | This uses bounded concurrent live Google News RSS + Bing News RSS searches plus optional local SQLite FTS5 pack hits to compute a single globally deduplicated, shared-domain-capped JSON/agent payload with per-query coverage counts and no external dependencies. | Persona: Maya, Devon. Domain Fit 3, User Pain 3, Build Feasibility 2, Research Backing 2. User Vision documents `last30days` multi-topic sweeps and SEO domain flooding (Hostinger 20/55 hits on `OpenClaw`); `pygooglenews` issue #41 and single-query wrappers lack cross-query dedup and shared domain caps. | Use this command to run 2 or more news queries in one globally deduplicated, domain-capped batch for research pipelines. Do NOT use this command for a single-query search (use 'news' instead) or verifying independent outlet count on one claim (use 'corroborate' instead). |
| 3 | Chronological story timeline and velocity | timeline "<query>" | 9/10 | hand-code | This uses live Google News RSS (`when:Nd`) merged with strictly date-filtered Bing News RSS and optional local SQLite `articles` to normalize >7d `08:00:00 GMT` timestamps, sort stories chronologically into daily/weekly buckets, flag >2x median volume spikes, and surface the lead headline per bucket with no external dependencies. | Persona: Devon, Maya. Domain Fit 3, User Pain 2, Build Feasibility 2, Research Backing 2. Brief live probing documented Google relevance-order sorting, >7d timestamp rounding, and Bing 2017/2023 stale hits; `pygooglenews` issues #47 and #34 highlight RSS date-parsing pain. | Use this command to see how coverage of a topic unfolded chronologically over days or weeks with daily volume and spike flags. Do NOT use this command for a flat relevance-ranked search (use 'news' instead) or independent-outlet verification (use 'corroborate' instead). |
| 4 | Saved beat watchlists with incremental diff | watch [add\|list\|remove\|run] | 9/10 | hand-code | This uses local SQLite `watches` and `watch_seen` tables combined with live Google/Bing RSS and synced local `articles` to return only newly arrived stories for saved topic, `--site`, or `--pack` beats since the previous run cursor with no external dependencies. | Persona: Devon, Priya. Domain Fit 3, User Pain 3, Build Feasibility 1, Research Backing 2. Brief Workflow #5 explicitly defines publisher/beat monitoring with diffing newly arrived stories since the previous cursor; `newsboat`/`miniflux` cannot diff ad-hoc topic or `site:` searches. | Use this command to save recurring topic, site, or pack beats and diff only newly arrived stories since the previous run. Do NOT use this command for one-off searches (use 'news' instead) or marking subscribed OPML feed items read/unread (use 'inbox' instead). |
| 5 | Offline full-text newsletter reader and link extractor | read <article-id> | 9/10 | hand-code | This uses stored `articles.content` (full-text `content:encoded` HTML up to 1.1 MB) and `summary` in local SQLite with Go stdlib HTML tokenization to render clean terminal text, extract outbound links (`--links`), and optionally mark the item read with no external dependencies. | Persona: Priya, Maya. Domain Fit 3, User Pain 2, Build Feasibility 2, Research Backing 2. Brief Data Profile and live probing verified 330 KB - 1.1 MB full-text RSS bodies across Substack, Axios, OpenAI, and Cloudflare; Workflow #3 and `newsboat`/`miniflux` workflows require offline full-text reading. | none |
| 6 | Cross-feed and pack-to-mainstream convergence | overlap | 8/10 | hand-code | This uses drain-first SQLite joins across local `articles`, `feeds`, and `clusters` with canonical URL matching and normalized `clean_title` token Jaccard similarity to surface stories appearing across 2+ independent subscribed feeds or bridging niche packs and mainstream clusters with no external dependencies. | Persona: Priya, Devon. Domain Fit 3, User Pain 2, Build Feasibility 2, Research Backing 1. Brief Data Layer defines `articles`, `feeds`, and `clusters` tables together and Workflows #2/#3 combine niche packs with mainstream front-page clusters; standalone RSS readers lack cross-feed clustering. | Use this command to find stories converging across multiple independent subscribed feeds or crossing between niche packs and mainstream clusters in local SQLite. Do NOT use this command for live web-wide corroboration of an arbitrary query (use 'corroborate' instead) or live front-page clusters (use 'top' instead). |
| 7 | Feed portfolio health, staleness, and noise audit | audit | 8/10 | hand-code | This uses a drain-first SQLite join across local `feeds` (`last_status`, `last_synced_at`, `etag`, `item_count`) and `articles` (`COUNT`, `MAX(published_at)`, unread ratio) to classify subscribed feeds as broken, stale, noisy/firehose, low-read, or healthy with cleanup actions and no external dependencies. | Persona: Priya. Domain Fit 2, User Pain 2, Build Feasibility 2, Research Backing 2. Brief live probing found 5 dead/0-item feeds (GlobeNewswire 403, GDELT timeout, Anthropic 404, Substack 0 bytes, Nature 0 items); `newsboat`/`miniflux` OPML curators must prune dead and noisy feeds manually. | Use this command to audit subscribed OPML and pack feeds for staleness, sync error streaks, firehose volume, and unread noise using local SQLite history. Do NOT use this command for live source reachability checks; use 'doctor' instead. |

### Killed candidates

| Feature | Kill Reason | Closest Surviving Sibling |
|---------|-------------|---------------------------|
| Unified morning front-page and pack briefing (`brief`) | Overlaps too closely with absorb #3 (`top`), which already parses Google News `<ol><li>` clusters and merges Memeorandum/Mediagazer signals. | `top` and `watch` |
| Side-by-side entity coverage comparison (`compare`) | Fails weekly-use bar and duplicates multi-query fetching already covered by `sweep` coverage stats. | `sweep` |
| Since-last-sync pack article delta (`delta`) | Redundant for local OPML triage because `inbox` tracks unread synced articles and `watch` tracks incremental beat diffs. | `watch` and `inbox` |
| Publisher domain quality and volume profiler (`publishers`) | Basic domain counts are already handled by framework `analytics` and actionable feed noise triage lives in `audit`. | `audit` and `analytics` |
| Most-cited outbound URLs across newsletters (`citations`) | Corpus-wide HTML link scraping pulls in heavy footer/unsubscribe boilerplate and is fragile in dogfood. | `read --links` and `overlap` |
| SEC EDGAR 8-K and corporate filings radar (`filings`) | Too narrow for a dedicated top-level command; `watch --pack filings-releases` and `corroborate` cover it cleanly. | `corroborate` and `watch` |
| AI topic news summarizer (`summarize`) | Killed inline under LLM dependency check; reframed via pipe-friendly `--agent --select` output. | `sweep` and `timeline` |
