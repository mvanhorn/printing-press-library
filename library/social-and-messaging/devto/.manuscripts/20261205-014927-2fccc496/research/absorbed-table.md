### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | List articles with tag/username/state/top filters | nickytonline/dev-to-mcp get_articles, furkankoykiran DevTo-MCP | (generated endpoint) articles get-articles | --json/--select, Retry-After aware, sync to SQLite |
| 2 | Latest articles | Forem API | (generated endpoint) articles get-latest-articles | paged, syncable |
| 3 | Get article by id | dev-to-mcp get_article (source) | (generated endpoint) articles get-article-by-id | body_markdown for agents |
| 4 | Get article by username/slug path | dev-to-mcp get_article (path) | (generated endpoint) articles get-article-by-path | |
| 5 | Search articles by query | dev-to-mcp search_articles | (generated endpoint) articles search-articles | plus offline FTS via search |
| 6 | Comments for an article | dev-to-mcp get_comments, DevTo-MCP comments | (generated endpoint) comments get-comments-by-article-id | |
| 7 | Single comment with replies | DevTo-MCP get comment | (generated endpoint) comments get-comment-by-id | |
| 8 | User by id | dev-to-mcp get_user | (generated endpoint) users get-user | |
| 9 | User by username | dev-to-mcp get_user (by_username) | (behavior in devto-pp-cli users get-user) pass by_username id with --url | documented in help |
| 10 | Popular tags | dev-to-mcp get_tags, DevTo-MCP tags | (generated endpoint) tags get-tags | |
| 11 | Supported tags | Forem API | (generated endpoint) tags get-supported-tags | |
| 12 | Organization profile | DevTo-MCP organizations | (generated endpoint) organizations get-organization | |
| 13 | Organization articles | DevTo-MCP organizations | (generated endpoint) organizations get-org-articles | |
| 14 | Organization members | DevTo-MCP organizations | (generated endpoint) organizations get-org-users | |
| 15 | Organizations list / by id | Forem API | (generated endpoint) organizations get-organizations | |
| 16 | Podcast episodes | Forem API | (generated endpoint) podcast-episodes get-podcast-episodes | |
| 17 | Video articles | Forem API | (generated endpoint) videos videos | |
| 18 | Trends, trend articles | Forem API | (generated endpoint) trends get-trends | |
| 19 | Profile image | Forem API | (generated endpoint) profile-images get-profile-image | |
| 20 | Retry on 429 honoring Retry-After | DevTo-MCP api-client (source) | (behavior in devto-pp-cli articles get-articles) generated client retries 429 with Retry-After | |
| 21 | Dropped: reading list, followers, follows/tags, articles/me, writes, analytics, admin | DevTo-MCP | dropped: requires api-key (lane policy: drop, do not stub) | |
