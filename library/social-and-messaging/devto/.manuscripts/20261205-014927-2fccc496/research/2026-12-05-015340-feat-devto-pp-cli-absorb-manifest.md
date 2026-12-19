# devto-pp-cli Absorb Manifest

Decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Accepted recommended shipping scope with lane limits: read-only commands only; everything needing an api-key is dropped (not stubbed). No stubs ship.

Sources: nickytonline/dev-to-mcp (source read: get_articles, get_article, get_user, get_tags, get_comments, search_articles), furkankoykiran/DevTo-MCP (source read: articles, comments, organizations, tags, retry-after client), pipeworx mcp-devto, sinedied/devto-cli (authoring only, write-side: out of scope), Forem OpenAPI 3.0.3.

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | List articles with tag/username/state/top filters | nickytonline/dev-to-mcp get_articles, furkankoykiran DevTo-MCP | (generated endpoint) articles get | --json/--select, Retry-After aware, sync to SQLite |
| 2 | Latest articles | Forem API | (generated endpoint) articles get-latest | paged, syncable |
| 3 | Get article by id | dev-to-mcp get_article (source) | (generated endpoint) articles get-by-id | body_markdown for agents |
| 4 | Get article by username/slug path | dev-to-mcp get_article (path) | (generated endpoint) articles get-by-path | |
| 5 | Search articles by query | dev-to-mcp search_articles | (generated endpoint) articles search | plus offline FTS via search |
| 6 | Comments for an article | dev-to-mcp get_comments, DevTo-MCP comments | (generated endpoint) comments get-by-article-id | |
| 7 | Single comment with replies | DevTo-MCP get comment | (generated endpoint) comments get-by-id | |
| 8 | User by id | dev-to-mcp get_user | (generated endpoint) users get | |
| 9 | User by username | dev-to-mcp get_user (by_username) | (generated endpoint) users get-by-username | documented in help |
| 10 | Popular tags | dev-to-mcp get_tags, DevTo-MCP tags | (generated endpoint) tags get | |
| 11 | Supported tags | Forem API | (generated endpoint) tags get-supported | |
| 12 | Organization profile | DevTo-MCP organizations | (generated endpoint) organizations get-username | |
| 13 | Organization articles | DevTo-MCP organizations | (generated endpoint) organizations articles get-org | |
| 14 | Organization members | DevTo-MCP organizations | (generated endpoint) organizations users get-org | |
| 15 | Organizations list / by id | Forem API | (generated endpoint) organizations get | |
| 16 | Podcast episodes | Forem API | (generated endpoint) podcast-episodes | |
| 17 | Video articles | Forem API | (generated endpoint) videos | |
| 18 | Trends, trend articles | Forem API | (generated endpoint) trends get | |
| 19 | Profile image | Forem API | (generated endpoint) profile-images | |
| 20 | Retry on 429 honoring Retry-After | DevTo-MCP api-client (source) | (behavior in devto-pp-cli articles get) generated client retries 429 with Retry-After | |
| 21 | Dropped: reading list, followers, follows/tags, articles/me, writes, analytics, admin | DevTo-MCP | dropped: requires api-key (lane policy: drop, do not stub) | |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Score | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|-------|------------------------|------------------|
| 1 | URL-aware article reader | devto-pp-cli read | hand-code | 9 | Resolves dev.to URL/path/id, prints front matter + body_markdown, optional flattened comments; no existing tool accepts URLs | Use this command to read a full article from a dev.to URL, path or id. Do NOT use it to list or rank articles; use 'articles get' or 'digest' instead. |
| 2 | Flattened comment thread | devto-pp-cli thread | hand-code | 9 | Walks nested children into depth-annotated plain-text rows with reply counts | Use this command for a readable, flat, depth-annotated comment thread. Do NOT use it when you need the raw nested JSON; use 'comments get-by-article-id' instead. |
| 3 | Multi-tag weekly digest | devto-pp-cli digest | hand-code | 8 | Dedupes synced tag feeds and ranks by reactions or velocity; API has single-tag raw top only | Use this command for a ranked, deduped feed across several tags from synced data. Do NOT use it for a single live tag query; use 'articles get' with --top instead. |
| 4 | Tag engagement rollup | devto-pp-cli tag-pulse | hand-code | 8 | Explodes tag_list arrays over the local store; framework analytics cannot group arrays | Use this command for engagement stats per tag or for one tag's related tags and top authors. Do NOT use it to list articles; use 'digest' instead. Do NOT use it for a single person; use 'author' instead. |
| 5 | Org engagement report | devto-pp-cli org-pulse | hand-code | 7 | Aggregates paged org articles into a window report | Use this command for an organization's aggregate publishing performance. Do NOT use it for one person; use 'author' instead. |
| 6 | Author profile report | devto-pp-cli author | hand-code | 7 | Cadence, median reactions, top tags, best posts from profile + articles | Use this command for one user's publishing stats. Do NOT use it for an organization; use 'org-pulse' instead. Do NOT use it for tag-wide author rankings; use 'tag-pulse <tag>' instead. |
| 7 | Unanswered questions finder | devto-pp-cli unanswered | hand-code | 5 | Local filter of synced tag feeds for comments_count=0, oldest first | Use this command to find recent articles nobody has replied to. Do NOT use it for popular content; use 'digest' instead. |

Hand-code count: 7. Spec-emits: 0. Stubs: none.
