# Mastodon CLI Brief

## API Identity
- Domain: Mastodon REST API (federated microblogging). Every instance (mastodon.social, fosstodon.org, hachyderm.io, ...) serves the same /api/v1 and /api/v2 surface.
- Users: researchers, journalists, devrel, social analysts, agents that need "what is the fediverse talking about right now" without an account.
- Data profile: public read-only. Trending statuses/tags/links, hashtag timelines, public timelines (instance-dependent), account profiles + statuses + followers/following, status context/threads, instance metadata (rules, peers, activity, ToS, privacy policy), custom emojis, profile directory, limited unauthenticated search (accounts + hashtags).
- Homepage: https://joinmastodon.org (docs https://docs.joinmastodon.org/api/)
- Data sources: none (single-service CLI; base URL configurable per instance, default https://mastodon.social)

## Reachability Risk
- None. Live probes 2026-12-05 against mastodon.social: 200 on trends/*, instance (v1+v2), instance/{activity,peers,rules,extended_description,privacy_policy,terms_of_service,translation_languages,domain_blocks}, custom_emojis, directory, accounts/{id}, accounts/lookup, accounts/{id}/{statuses,followers,following,featured_tags,endorsements}, statuses/{id}, statuses/{id}/{context,favourited_by,reblogged_by,history}, tags/{name}, timelines/tag/{hashtag}, v2/search (accounts+hashtags only).
- Tier/permission hints from 4xx body: `{"error":"This method requires an authenticated user"}` (422) on /api/v1/timelines/public at mastodon.social and mstdn.social; the same endpoint is 200 on fosstodon.org and hachyderm.io. accounts/search, statuses/{id}/quotes, announcements require OAuth (dropped).
- Rate limit: x-ratelimit-limit 300 per 5 minutes per IP; pagination via Link headers (max_id/min_id/since_id for timelines, offset for trends/directory).
- Probe-safe endpoint used: GET /api/v1/instance

## Top Workflows
1. "What's trending on the fediverse now?" - trends statuses/tags/links, across one or several instances.
2. Hashtag monitoring - timelines/tag/{hashtag} with any[]/all[]/none[], local/remote filters; tag info + 7-day usage history.
3. Account research - lookup @user@domain, profile, recent statuses (exclude replies/reblogs, only media, pinned, tagged), followers/following.
4. Thread reading - status + context (ancestors/descendants) as a readable thread; who boosted/favourited.
5. Instance due diligence - rules, ToS, privacy policy, activity stats, peers, domain blocks, languages.

## Table Stakes
- toot (Python, 1.3k stars): timeline, tags, whois, thread, instance; requires login for most reads.
- madonctl (Go): instance, timeline, status show/context, account show; mostly auth-oriented.
- Both require an account; neither works keyless or emits agent-friendly JSON across instances. Table stakes: instance base URL flag, JSON/CSV output, pagination limits, hashtag timeline, account statuses, thread context, trends.

## Data Layer
- Primary entities: statuses (from trends, tag timelines, account statuses), accounts, tags (with history), links.
- Sync cursor: status id (snowflake, monotonic) per source; offset for trends.
- FTS/search: local full-text over synced status content (HTML stripped) and account display names, since unauthenticated server-side status search is disabled.

## Product Thesis
- Name: mastodon-pp-cli
- Why it should exist: zero-setup, keyless, instance-agnostic reader for the public fediverse with agent-native JSON, local store for offline search over trending posts and hashtag timelines, and cross-instance trend comparison. No OAuth, no app registration.

## Build Priorities
1. Full public read surface from the community OpenAPI (abraham/mastodon-openapi), filtered to keyless GETs.
2. Configurable instance base URL (env + flag), default https://mastodon.social.
3. Thread rendering (status + context), trends across instances, hashtag pulse (usage history), local sync + search of statuses.
