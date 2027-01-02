# DEV Community (Forem) CLI Brief

## API Identity
- Domain: Developer blogging community (dev.to), built on the open-source Forem platform. API v1 is the Forem REST API.
- Users: Developers and agents that read, triage, and research dev.to content: top/latest/tagged articles, full article bodies (markdown + html), comment threads, tags, user and organization profiles.
- Data profile: Public read surface needs no key (spec marks these operations `security: []`). Writes, reading lists, followers, analytics, admin need an `api-key` header and are out of scope for this build.
- Homepage: https://dev.to (API docs https://developers.forem.com/api/v1, OpenAPI source https://raw.githubusercontent.com/forem/forem/main/swagger/v1/api_v1.json)
- Data sources: none (single service)

## Reachability Risk
- Low for reachability, medium for throughput. All keyless GETs return 200 with a plain UA. Burst traffic gets `429 Retry later` with a `Retry-After` header (observed 3-23s) after a handful of requests. The CLI must honor Retry-After and keep paging conservative.
- Probe-safe endpoint used: GET /api/articles?per_page=1

## Top Workflows
1. Feed scanning: top articles over N days, optionally per tag (`articles --top 7 --tag go`), latest/rising.
2. Read one article in full: by id or by `username/slug` path or dev.to URL, body_markdown output for agents.
3. Comment threads: full nested tree for an article (`comments --a-id`), single comment subtree.
4. People and orgs: user by username, org profile, org members, org articles, user's articles.
5. Tags discovery: popular tags, tag summaries; search articles by query.

## Table Stakes
- From nickytonline/dev-to-mcp, furkankoykiran/DevTo-MCP, pipeworx mcp-devto: get_articles (tag/username/top/state filters), get_article (id or path), get_comments, get_user (id/username), get_tags, get_organization, search_articles, org articles/users.
- Retry/rate-limit aware client (furkankoykiran highlights this).
- Pagination via page/per_page.

## Data Layer
- Primary entities: articles (id, path, tags, reactions, comments_count, published_at, reading_time), comments (id_code tree), users, organizations, tags.
- Sync cursor: published_at on latest articles; page-based pulls for tag/top feeds.
- FTS/search: local FTS over synced article titles/descriptions/tags (and bodies when fetched) for offline search.

## Product Thesis
- Name: devto-pp-cli
- Why it should exist: Existing tools are MCP servers or authoring/publishing CLIs. Nothing gives an agent a fast, keyless, rate-limit-aware terminal reader with flattened comment threads, URL-or-path article resolution, and a local store for offline search and trend rollups.

## Build Priorities
1. Keyless article/comment/user/org/tag reads with Retry-After-aware client and descriptive User-Agent.
2. `read <url|path|id>`: resolves a dev.to URL to the article and prints markdown body (agent-friendly).
3. `thread <article>`: flattened, depth-annotated comment thread with author and reply counts.
4. Local sync + offline search of articles; tag/author rollups (top tags by reactions over synced set).
5. Drop everything needing api-key (articles/me, readinglist, followers, follows, analytics, writes, admin).

## Reachability Gate
- Decision: PASS
- Evidence: GET https://dev.to/api/articles?per_page=1 -> 200 (2026-12-05T09:56:54Z)
