# Lemmy CLI Brief

## API Identity
- Domain: Lemmy, the federated link aggregator (Reddit-style communities, posts, threaded comments) on the fediverse. HTTP API v3 (Lemmy 0.19.x), served by every instance at `https://<instance>/api/v3`.
- Users: fediverse readers, researchers/journalists tracking discussions, community moderators watching modlogs, instance admins comparing federation, agents that need to read public discussion threads.
- Data profile: public, keyless read surface for site info, communities, posts, comments, users, modlog, search and federated instance lists. Writes (post, vote, inbox, resolve_object, site_metadata) need a JWT and are out of scope.
- Homepage: https://join-lemmy.org (project site; source https://github.com/LemmyNet/lemmy)
- Data sources: none (single service, any instance; default https://lemmy.world, overridable)

## Reachability Risk
- Low. Live probes against lemmy.world 2026-12-05 returned 200 for /site, /post/list, /post, /comment/list, /comment, /community, /community/list, /search, /user, /modlog, /federated_instances without auth. /post/site_metadata returns 401 incorrect_login and /resolve_object 400 for anonymous callers: dropped.
- Official docs URL https://join-lemmy.org/api/ now returns 404; the machine-readable source used is the community OpenAPI spec MV-GH/lemmy_openapi_spec (v0.19.11), verified against live responses. Its object-style exploded query params are rewritten as explicit query params in our spec.
- Instances apply per-IP rate limits (lemmy.world default ~ a few hundred reads/min); federated_instances is ~4 MB.

## Top Workflows
1. Read a community's front page (hot/new/top posts) and drill into a post's comment thread.
2. Search an instance for posts/communities/users/comments matching a term.
3. Look up a user profile with their recent posts and comments.
4. Discover communities (top by subscribers/activity) and inspect one community's stats and moderators.
5. Audit moderation: read the modlog for a community or instance; list federated/blocked instances.

## Table Stakes
- pythorhead (PyPI) and lemmy-js-client cover every endpoint as library calls; no maintained read CLI exists. Table stakes are: post list with sort/type/community filters, post+comments read, community get/list, user details, search with type filter, site info, modlog, federated instances, configurable instance base URL, pagination.

## Data Layer
- Primary entities: posts, comments, communities, persons.
- Sync cursor: page/limit (post list also exposes next_page cursor).
- FTS/search: local search over synced post titles/bodies and comment content.

## Product Thesis
- Name: lemmy-pp-cli
- Why it should exist: one keyless, instance-agnostic, agent-friendly terminal reader for the Lemmy fediverse with JSON output, thread rendering and instance federation insight, which no existing tool provides outside of library code.

## Build Priorities
1. Generated endpoint coverage for all keyless GET reads with explicit flags.
2. Thread view: post + nested comment tree in one call.
3. Instance-agnostic `--instance`/base URL override; community `name@instance` addressing.
4. Federation summary (linked/allowed/blocked counts by software).

## Live probe evidence (2026-12-05)
- https://lemmy.world/api/v3/site -> 200, version 0.19.21 (default instance).
- https://lemmy.ml/api/v3/site -> 200, version 0.19.21 (second instance used for instance compare and community-at-instance handles such as the linux community on lemmy.ml).
- https://lemmy.world/api/v3/search?q=https://github.com/LemmyNet/lemmy&type_=Url -> 200, posts in several communities linking the Lemmy repo on github.com (crossposts fixture).
