# Bluesky CLI Absorb Manifest

Approval: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Accepted recommended scope: read-only, keyless only. Dropped (need auth/app password): posting, replies, likes/reposts/follows mutations, timeline, notifications, getActorLikes, getKnownFollowers, DMs, bookmarks, preferences.

Sources: mattn/bsky (Go CLI), bluesky-social/goat, brianellin/bsky-mcp-server, @atproto/api, atproto (Python).

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Show profile | mattn/bsky `profile`, bsky-mcp-server get-profile | (generated endpoint) actor get | Keyless; handle or DID; --select |
| 2 | Batch profiles | @atproto/api getProfiles | (generated endpoint) actor get-many | Up to 25 actors in one call |
| 3 | Search users | bsky-mcp-server search-people | (generated endpoint) actor search | Keyless, cursor paging |
| 4 | Handle typeahead | @atproto/api searchActorsTypeahead | (generated endpoint) actor typeahead | Fast prefix lookup |
| 5 | Author feed / user posts | mattn/bsky `timeline -H`, bsky-mcp get-user-posts | (generated endpoint) feed author | Filters (posts_no_replies, media, video), pins |
| 6 | Read custom feed | bsky-mcp get-feed | (generated endpoint) feed get | Keyless read of any feed generator |
| 7 | Feed generator info | @atproto/api getFeedGenerator(s) | (generated endpoint) feed generator | Online/valid status |
| 8 | Actor's feeds | @atproto/api getActorFeeds | (generated endpoint) feed actor-feeds | |
| 9 | List feed | @atproto/api getListFeed | (generated endpoint) feed list | |
| 10 | Suggested feeds | @atproto/api getSuggestedFeeds | (generated endpoint) feed suggested | |
| 11 | Post thread | mattn/bsky `thread`, bsky-mcp get-post-thread | (generated endpoint) post thread | depth/parentHeight control |
| 12 | Get posts by URI | @atproto/api getPosts | (generated endpoint) post get | Batch up to 25 |
| 13 | Likers of a post | mattn/bsky `likes`, bsky-mcp get-likes | (generated endpoint) post likes | |
| 14 | Reposters | mattn/bsky `reposts` | (generated endpoint) post reposted-by | |
| 15 | Quote posts | @atproto/api getQuotes | (generated endpoint) post quotes | |
| 16 | Search posts | mattn/bsky `search`, bsky-mcp search-posts | (generated endpoint) post search | Keyless via api.bsky.app, author/lang/since/until/tag filters |
| 17 | Followers | mattn/bsky `followers`, bsky-mcp get-followers | (generated endpoint) graph followers | Cursor paging, sync to store |
| 18 | Follows | mattn/bsky `follows`, bsky-mcp get-follows | (generated endpoint) graph follows | |
| 19 | Relationships | @atproto/api getRelationships | (generated endpoint) graph relationships | Who follows whom, blocks |
| 20 | Suggested follows | @atproto/api getSuggestedFollowsByActor | (generated endpoint) graph suggested-follows | |
| 21 | Lists by actor / list members | bsky-mcp get-list | (generated endpoint) list by-actor, list get | |
| 22 | Starter packs | @atproto/api getStarterPack(s), searchStarterPacks | (generated endpoint) starterpack get/get-many/by-actor/search | |
| 23 | Labeler services | @atproto/api labeler.getServices | (generated endpoint) labeler services | |
| 24 | Trending topics | bsky-mcp get-trends | (generated endpoint) trends topics, trends list | Keyless |
| 25 | Popular feeds | @atproto/api unspecced.getPopularFeedGenerators | (generated endpoint) trends popular-feeds | |
| 26 | Resolve handle | goat `resolve`, mattn/bsky | (generated endpoint) identity resolve-handle | |
| 27 | Raw record get | goat `get` | (generated endpoint) record get | Any collection/rkey |
| 28 | Offline search over synced posts | none | (behavior in bluesky-pp-cli search) FTS over synced author feeds | Offline, regex, SQL |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|-------|--------------|------------------------|------------------|
| 1 | Thread flatten / unroll | post flatten | 9/10 | hand-code | Walks the nested thread tree into flat ordered rows; --author-only unrolls a self-thread; accepts bsky.app URLs | Use this command for a flat, ordered, citable copy of a conversation or an author's unrolled self-thread. Do NOT use it for the raw nested thread payload; use 'post thread' instead. |
| 2 | Account activity rollup | activity | 8/10 | hand-code | Joins author-feed pages with facet/embed parsing into a per-window summary | Use this command for a per-account summary over a time window. Do NOT use it to list the posts themselves; use 'feed author' instead. Do NOT use it for arbitrary group-bys over synced tables; use 'analytics' instead. |
| 3 | Follower diff | graph diff | 8/10 | hand-code | Persists follower snapshots in SQLite across runs; no endpoint offers diffs | Use this command to see follower changes since the last snapshot. Do NOT use it for a one-off follower list; use 'graph followers' instead. |
| 4 | Fresh search hits | fresh | 8/10 | hand-code | Seen-state dedupe in SQLite turns the capped unauthenticated search page into a repeatable alert | Use this command to re-run a saved search and get only new posts. Do NOT use it for a one-off search; use 'post search' instead. Do NOT use it for offline search over synced posts; use 'search' instead. |
| 5 | Post amplifiers | post amplifiers | 7/10 | hand-code | Joins reposters + quoters (+ likers) and ranks by follower reach via batched getProfiles | Use this command to rank who spread a post, by audience size. Do NOT use it to list raw likers, reposters or quoters; use 'post likes', 'post reposted-by' or 'post quotes' instead. |
| 6 | Audience overlap | graph overlap | 7/10 | hand-code | Two-actor follower/follow set join with Jaccard | Use this command to compare two accounts' audiences. Do NOT use it to check whether two accounts follow each other; use 'graph relationships' instead. |
| 7 | Starter pack members | starterpack members | 7/10 | hand-code | Chains starter pack -> list -> profiles into an enriched roster | Use this command for an enriched member roster of a starter pack. Do NOT use it for starter pack metadata; use 'starterpack get' instead. |

Hand-code count: 7. Spec-emits: 0. Stubs: none.
