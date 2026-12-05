# Lobsters CLI Brief

## API Identity
- Domain: lobste.rs, a computing-focused link aggregation and discussion community (invite-only for posting, fully public to read).
- Users: developers and agents that want to read hot/new stories, tags, comment threads, and user activity from Lobsters.
- Data profile: public read-only JSON. Appending `.json` to most HTML routes returns JSON. No API key, no OAuth. Responses are small (25 stories per page).
- Homepage: https://lobste.rs (about page https://lobste.rs/about documents per-tag and multi-tag feeds).
- Data sources: none (single service).

## Verified Endpoints (live probe 2026-12-05, all HTTP 200 application/json)
- GET /hottest.json, /page/{n}.json : front page, 25 stories/page
- GET /newest.json, /newest/page/{n}.json : newest stories
- GET /active.json, /active/page/{n}.json : stories with recent comment activity
- GET /t/{tag}.json, /t/{tag}/page/{n}.json : stories for a tag; comma-separated multi-tag (/t/go,rust.json) works
- GET /categories/{category}.json : stories by tag category (languages, os, practices, ...)
- GET /domains/{domain}.json, /domains/{domain}/page/{n}.json : stories by link domain
- GET /tags.json : 117 tags with tag, description, category, active, is_media, privileged, hotness_mod
- GET /s/{short_id}.json : one story plus flat `comments` array (each with depth, parent_comment, comment_plain, commenting_user, score)
- GET /~{username}.json : user profile (karma, created_at, about, invited_by_user, github_username)
- GET /~{username}/stories.json : stories submitted by a user
- Not JSON: /search (HTML only), /comments.json 404, /top/* 404, /u/{user}.json 404, ?page= query ignored (path pagination only).
- Story fields: short_id, created_at, title, url, score, flags, comment_count, description, description_plain, submitter_user, user_is_author, tags[], short_id_url, comments_url.

## Reachability Risk
- Low. All endpoints returned 200 to plain curl with a custom User-Agent. No rate-limit headers are published; the site runs on a single small VPS, so the CLI should use a polite default rate limit (about 1 request/second) and a descriptive User-Agent.
- Probe-safe endpoint used: GET /hottest.json

## Top Workflows
1. "What's hot on Lobsters right now?" : hottest/newest/active with tag filtering and compact agent output.
2. Read a story's discussion as a threaded tree: /s/{id}.json rendered with depth indentation, top comments, and comment search.
3. Follow topics: stories for one or more tags or a tag category, list and describe tags.
4. Domain and user lookups: what's been posted from github.com or a blog, a user's profile and submissions.
5. Offline digest: sync front/new pages into SQLite, then search titles/comments locally and diff what's new since last check.

## Table Stakes (from neonmodem, xfbs/lobsters, pipeworx mcp-lobsters)
- List hottest/newest stories; story detail with comments; filter by tag; read-only without an account.
- MCP tools: trending stories, latest stories, story with comments, stories by tag.

## Data Layer
- Primary entities: stories, comments, tags, users.
- Sync cursor: short_id plus created_at; newest pages until a known short_id is reached.
- FTS/search: story titles + description_plain, comment_plain. Lobsters has no JSON search endpoint, so local FTS is the only agent-friendly search.

## Product Thesis
- Name: lobsters-pp-cli
- Why it should exist: no Go/agent-native Lobsters CLI exists. Existing tools are a TUI (neonmodem), a Rust crate, and a hosted MCP. This gives typed JSON output, threaded comment rendering, tag/domain/user reads, a local store with FTS, and an MCP surface in one keyless binary.

## Build Priorities
1. Story feeds: hottest, newest, active, tag(s), category, domain, user stories, with page support.
2. Story + comment thread reader (tree view, top-N, author filter).
3. Tags list/describe, user profile.
4. Local sync + FTS search + "since last check" diff.
5. Tag/domain rollups over synced data (which tags/domains trend).
