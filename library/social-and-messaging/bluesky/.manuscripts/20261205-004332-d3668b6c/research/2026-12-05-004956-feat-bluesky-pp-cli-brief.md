# Bluesky CLI Brief

## API Identity
- Domain: Bluesky social network AppView (AT Protocol), public read XRPC at https://public.api.bsky.app/xrpc/
- Users: researchers, journalists, devrel/community managers, agents that need to read public Bluesky profiles, feeds, threads, follower graphs, and search posts.
- Data profile: profiles (DID + handle), posts (AT-URI + CID), threads (nested replies), feed generators, lists, starter packs, follower graphs, trending topics. All public; cursor pagination on most list methods.
- Homepage: https://bsky.app (official docs https://docs.bsky.app/docs/api/)
- Data sources: none (single-service CLI)

## Spec Source
- No official OpenAPI exists (bsky-docs has none; atproto-openapi-types repo is gone). The official machine-readable contract is the Lexicon JSON in github.com/bluesky-social/atproto (packages/bsky/lexicons + lexicons/com/atproto). Converted 33 keyless query methods to OpenAPI 3.0 with a local converter (lex2openapi.py). Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.

## Reachability Risk
- Low. All 33 methods returned 200 keyless from this host on 2026-12-05.
- app.bsky.feed.searchPosts returns an HTML 403 on public.api.bsky.app (cache host) but 200 on api.bsky.app; spec routes search to api.bsky.app via operation-level server. Unauthenticated search pagination (cursor) returned 403 on api.bsky.app: first page only without auth.
- getKnownFollowers, getActorLikes, timeline, notifications, preferences need auth: excluded.
- com.atproto.repo.listRecords / describeRepo return 501 on the AppView (PDS-only): excluded.

## Top Workflows
1. Look up a profile by handle or DID and read its recent posts (getProfile + getAuthorFeed).
2. Read a full conversation thread from a bsky.app post URL (getPostThread; accept https://bsky.app/profile/<h>/post/<rkey> and convert to AT-URI).
3. Search posts by keyword/author/date (searchPosts with from:, since, until, lang, sort).
4. Map a social graph: followers/follows/relationships between accounts.
5. Discover: trending topics, popular feeds, starter packs, read a custom feed.

## Table Stakes
- Profile get/batch get, actor search + typeahead, author feed with filters, feed read by generator URI, thread read, likes/reposts/quotes for a post, followers/follows, lists, starter packs, handle resolve, raw record get.
- Competitors: mattn/bsky (Go CLI, login required, posting-focused), bluesky-social/goat (atproto infra CLI: repo/identity/firehose, not AppView reads), @atproto/api SDK, atproto Python SDK, community bsky MCP servers (login-based).

## Data Layer
- Primary entities: profiles, posts (from author feeds/search/thread), follows edges.
- Sync cursor: XRPC cursor on getAuthorFeed/getFollowers/getFollows.
- FTS/search: local FTS over synced post text for offline grep across authors.

## Product Thesis
- Name: bluesky-pp-cli
- Why it should exist: keyless, read-only, agent-native Bluesky reader. Existing CLIs require an app password and focus on posting; this one needs no login, accepts bsky.app URLs and handles anywhere an AT-URI or DID is expected, and outputs compact JSON for agents.

## Build Priorities
1. Full keyless read surface from the lexicons (33 methods).
2. URL/handle normalization: bsky.app post/profile/feed/list URLs -> AT-URIs.
3. Offline store + search of synced author posts; thread flattening for agents.

## Example Accounts (verified live 2026-12-05)
- bsky.app (did:plc:z72i7hdynmk6r22z27h6tvur), jay.bsky.team (did:plc:oky5czdrnfjpqslsw2a5iclo); hosts api.bsky.app and public.api.bsky.app.
