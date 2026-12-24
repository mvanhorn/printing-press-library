# Lobsters CLI Absorb Manifest

Gate decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Accepted recommended shipping scope: read-only commands only; nothing requires paid plans, credentials, or keys, so nothing was dropped. No stubs.

Sources surveyed: neonmodem (github.com/mrusme/neonmodem, Lobsters read-only backend), xfbs/lobsters (Rust client + TUI), pipeworx mcp-lobsters (hosted MCP: trending, latest, story with comments, by tag), lobste.rs/about (documented .json and per-tag feeds).

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-------------|--------------------|-------------|
| 1 | Hottest stories (front page) | neonmodem; mcp-lobsters trending | (generated endpoint) stories hottest | --json/--select/--compact, page flag, offline cache |
| 2 | Newest stories | mcp-lobsters latest | (generated endpoint) stories newest | same |
| 3 | Active stories | lobste.rs /active | (generated endpoint) stories active | same |
| 4 | Stories for one or more tags | mcp-lobsters by tag | (generated endpoint) tags stories | multi-tag comma list, paging |
| 5 | Stories by tag category | lobste.rs /categories | (generated endpoint) categories stories | |
| 6 | Stories by link domain | lobste.rs /domains | (generated endpoint) domains stories | paging |
| 7 | Story with comments | mcp-lobsters story details; xfbs/lobsters | (generated endpoint) stories get | typed JSON |
| 8 | Tag catalog | lobste.rs /tags | (generated endpoint) tags list | category/media fields |
| 9 | User profile | lobste.rs /~user | (generated endpoint) users get | |
| 10 | User submissions | lobste.rs /~user/stories | (generated endpoint) users stories | |
| 11 | Offline search over stories | none (site search is HTML only) | lobsters-pp-cli search | local FTS |
| 12 | Local sync | Printing Press framework | lobsters-pp-cli sync | SQLite store |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|------------------|
| 1 | Threaded discussion reader | thread <short_id> | 9/10 | hand-code | GET /s/{id}.json; rebuild tree from parent_comment/depth; rank subtrees by score; author filter; tree/JSON/markdown output | Brief workflow 2 and build priority 2; mcp-lobsters returns flat comments only | Use this command to read a story's discussion as a threaded tree with score, depth and author filters. Do NOT use it for the raw story record or flat comment JSON; use 'stories get' instead. |
| 2 | Since-last-check diff | unseen | 9/10 | hand-code | Live feed fetch anti-joined on short_id against a local seen table; --mark records them | Brief workflow 5 and build priority 4 | Use this command to list only stories you haven't seen since your last check. Do NOT use it to download stories into the local store; use 'sync' instead. |
| 3 | Merged interest radar | radar --tags --domains --users | 8/10 | hand-code | Fans out to /t, /domains, /~user/stories at 1 req/s, dedupes by short_id, records matched_by | Brief workflows 3 and 4 | Use this command to merge several tag, domain and user feeds into one deduplicated list. Do NOT use it for a single tag; use 'tags stories' instead. |
| 4 | Tag/domain trend rollup | trends --by tag\|domain | 8/10 | hand-code | SQLite group-by over synced stories by tag or url host, current vs previous window | Brief build priority 5 | Use this command for Lobsters-specific tag or domain momentum with a window comparison. Do NOT use it for arbitrary group-by counts over synced tables; use 'analytics' instead. |
| 5 | User dossier | dossier <username> | 7/10 | hand-code | /~user.json + /~user/stories.json joined into tag distribution, mean score, author ratio, top domains | Brief workflow 4; profile fields verified | Use this command for a computed activity summary of one user. Do NOT use it for the raw profile record; use 'users get' instead. |
| 6 | Score velocity | rising | 6/10 | hand-code | story_snapshots table recorded per observation; rank by score/comment gain per hour between latest two snapshots | Brief workflow 5; score/comment_count fields | none |

Hand-code commitment: 6 of 6 novel features are hand-code; 0 spec-emits.
