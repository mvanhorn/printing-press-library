Manifest transcendence rows: 7 planned, 7 built. Phase 3 will not pass until all 7 ship.

## Build log
- P0/P1: generator emitted 33 typed endpoint commands across actor, feed, post, graph, list, starterpack, labeler, trends, identity, record from the lexicon-derived OpenAPI. post search routed to api.bsky.app via operation-level server.
- P2 (hand-code, all live-verified 2026-12-05 against public.api.bsky.app / api.bsky.app):
  - post flatten (thread -> flat rows; --author-only unroll): 167 rows depth 1; unroll of bsky.app orientation thread = 7 posts.
  - post amplifiers: reposters+quoters(+likers) ranked by followers. Fix during build: getPosts returns 500 for handle-authority AT-URIs, so URIs are canonicalized to DID first.
  - graph diff: SQLite snapshots (bsky_graph_snapshot*); baseline then diff; removals only tracked when both snapshots complete.
  - graph overlap: shared/unique/Jaccard over paged follows/followers.
  - starterpack members: starter pack -> list -> getProfiles roster.
  - fresh: searchPosts first page + per-query seen set (bsky_fresh_seen).
  - activity: author-feed window rollup (originals/replies/quotes/reposts, posts/day, top posts, hashtags, link domains, langs).
- Shared helpers: internal/cli/bsky_helpers.go (URL->AT-URI normalization, paged actor lists, batched getProfiles). Unit tests: internal/cli/bsky_logic_test.go.
- Data-source: all 7 annotated live (graph diff and fresh also write local snapshot state).
