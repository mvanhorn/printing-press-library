# Socrata Discovery CLI Absorb Manifest

Sources: sodapy (Python, `Socrata.datasets()` catalog call), RSocrata (`ls.socrata`), opengov-mcp-server (catalog search tool), and the Socrata Discovery API surface verified live on 2026-12-05.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Search the cross-portal catalog with every filter | sodapy datasets(), RSocrata ls.socrata | (generated endpoint) assets list | Typed flags for every filter, --json/--select, offset paging |
| 2 | Asset metadata by 4x4 id | sodapy get_metadata | (generated endpoint) assets get | Several ids in one call, compact selection |
| 3 | Category counts | Discovery API | (generated endpoint) categories list | Global or per-portal, CSV/JSON |
| 4 | Tag counts | Discovery API | (generated endpoint) tags list | Global or per-portal |
| 5 | Title autocomplete | Discovery API | (generated endpoint) autocomplete list | Scriptable |
| 6 | Portal facets | Discovery API | (generated endpoint) facets get | Asset type, category, tag and custom-metadata facets |
| 7 | Offline catalog and full-text search | Printing Press framework | socrata-discovery-pp-cli sync | Local SQLite mirror plus FTS via `search` |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Portal grouping (9/10) | portals | hand-code | Pages the flat search and groups hits by portal with count, top asset and latest update | Use this command to see which portals publish a topic. Do NOT use it for a flat ranked list of assets; use 'assets list' instead. |
| 2 | Column search (9/10) | columns | hand-code | AND-intersects requested columns across assets and reports the matched field names and types, grouped by portal | Use this command to find datasets that carry given columns. Do NOT use it to compare two known datasets; use 'joinable' instead. |
| 3 | Portal overview (9/10) | overview | hand-code | Combines facets, counts, most-viewed, most recently updated and stale share for one or more portals side by side | Use this command for a summary of one or more portals. Do NOT use it to list every stale dataset; use 'stale' instead. |
| 4 | Freshness audit (8/10) | stale | hand-code | Pages oldest-first and computes data age, ranked by recent views | Use this command for a per-asset list of out-of-date datasets. Do NOT use it for a portal overview; use 'overview' instead. |
| 5 | Joinability check (7/10) | joinable | hand-code | One ids= call, then normalized field intersection with datatype mismatch flags | Use this command to check whether specific known datasets share join keys. Do NOT use it to discover datasets by column; use 'columns' instead. |
| 6 | View lineage (6/10) | lineage | hand-code | Resolves parent_fxf to the parent dataset and lists derived views through parent_ids | none |

Stubs: none. Dropped: /users (needs auth), legacy /domains /categories /tags (404), per-dataset SODA row queries (out of scope, covered by another CLI).

Gate decision: approved full manifest (7 absorbed + 6 novel hand-code, read-only, no stubs). Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
