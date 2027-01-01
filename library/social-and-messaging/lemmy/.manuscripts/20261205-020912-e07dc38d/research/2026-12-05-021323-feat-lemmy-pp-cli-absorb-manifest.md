# Lemmy CLI Absorb Manifest

Accepted under: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Scope: read-only keyless commands only; JWT-gated surfaces (post/site_metadata, resolve_object, votes, inbox, writes) dropped, not stubbed. No stubs.

Sources: pythorhead (https://github.com/db0/pythorhead), lemmy-js-client (https://github.com/LemmyNet/lemmy-js-client), MV-GH/lemmy_openapi_spec. No MCP server, Claude plugin or CLI for Lemmy reads was found.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Get site info (name, version, admins, counts) | pythorhead site.get / lemmy-js-client getSite | (generated endpoint) site get | --select, base URL override |
| 2 | List posts with sort/type/community filters | pythorhead post.list / getPosts | (generated endpoint) posts list | enum-validated sort/listing, cursor pagination |
| 3 | Get a post | pythorhead post.get / getPost | (generated endpoint) posts get | --select for nested post_view |
| 4 | List comments for a post/community | pythorhead comment.list / getComments | (generated endpoint) comments list | max_depth, sort, parent_id |
| 5 | Get a comment | lemmy-js-client getComment | (generated endpoint) comments get | --json |
| 6 | Get a community (name, id, name@instance) | pythorhead community.get / getCommunity | (generated endpoint) communities get | moderators included |
| 7 | List communities | pythorhead community.list / listCommunities | (generated endpoint) communities list | sort by TopMonth etc. |
| 8 | Get user details with posts/comments | pythorhead user.get / getPersonDetails | (generated endpoint) users get | username or id |
| 9 | Search posts/comments/communities/users | pythorhead search / lemmy-js-client search | (generated endpoint) site search | type / listing / community filters |
| 10 | Read modlog | lemmy-js-client getModlog | (generated endpoint) modlog list | filter by community/mod/type |
| 11 | List federated instances | lemmy-js-client getFederatedInstances | (generated endpoint) federation instances | --select to trim the 4 MB payload |
| 12 | Instance selection | pythorhead Lemmy(api_base_url) | (behavior in lemmy-pp-cli doctor) base URL configurable via env/config | works with any instance |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|------------------|
| 1 | Thread view | thread | 9/10 | hand-code | GET /post plus paged GET /comment/list, nested tree rebuilt from each comment's path | Brief workflow 1, build priority 2 | Use this command to read a post together with its full nested comment tree. Do NOT use it to page through a flat list of comments; use 'comments list' instead. |
| 2 | Federation summary | federation summary | 8/10 | hand-code | One GET /federated_instances rolled up by state, software and version; --domain reports one domain | Brief build priority 4 | Use this command for counts and rollups of this instance's federation. Do NOT use it to list every federated instance; use 'federation instances' instead. |
| 3 | Modlog digest | modlog digest | 8/10 | hand-code | Paged GET /modlog bucketed by action type and moderator inside a --since window | Brief users (moderators), workflow 5 | Use this command for counts of moderation actions grouped by type and moderator. Do NOT use it to read individual modlog entries; use 'modlog list' instead. |
| 4 | Community compare | communities compare | 7/10 | hand-code | One GET /community per argument, counts side by side, name@instance aware | Brief workflow 4, build priority 3 | Use this command to compare stats across two or more communities. Do NOT use it for one community's full details; use 'communities get' instead. |
| 5 | Community moderators | communities mods | 7/10 | hand-code | GET /community moderators, then GET /user per moderator for counts, age, ban flag, other moderated communities | Brief workflow 4 | none |
| 6 | User activity | users activity | 7/10 | hand-code | Paged GET /user grouped by community with counts, score totals, top items, first/last activity | Brief workflow 3 | Use this command for a digest of where and how much a user posts. Do NOT use it to fetch the raw profile; use 'users get' instead. |
| 7 | Crossposts | posts crossposts | 6/10 | hand-code | GET /search type_=Url grouped by community with score and comment totals | Brief users (researchers) | none |
| 8 | Instance compare | instance compare | 6/10 | hand-code | One GET /site per host, counts and version side by side | Brief users (instance admins) | Use this command to compare several instances. Do NOT use it for this instance's own site info; use 'site get' instead. |
