# Figshare CLI Absorb Manifest

Gate decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Accepted the recommended shipping scope: read-only commands only; dropped (not stubbed) everything needing OAuth, accounts, uploads, or file-byte downloads.

Sources surveyed: pipeworx mcp-figshare (MCP, search/get), Digital Science figshare-user-documentation MCP PR (token-based, account-centric), pyfigshare (upload/download/quota CLI), cthoyt figshare-client, cognoma/figshare (list files), pigshare (institutional), rOpenSci rfigshare (archived).

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | List public articles with filters | Figshare API / pyfigshare | (generated endpoint) articles list | item-type, published/modified since, institution, group, doi filters; --json/--select |
| 2 | Search articles | pipeworx mcp-figshare | (generated endpoint) articles search | JSON body flags, agent output |
| 3 | Article details | pipeworx mcp-figshare | (generated endpoint) articles get | --select narrowing |
| 4 | Article versions + version details | figshare-client | (generated endpoint) articles versions | typed output |
| 5 | Article files list / file details | cognoma/figshare | (generated endpoint) articles files | md5/size metadata, no download |
| 6 | Version embargo / confidentiality | Figshare API | (generated endpoint) articles version-embargo | read-only |
| 7 | Collections list/search/get/versions/articles | Figshare API | (generated endpoint) collections list | full public collection surface |
| 8 | Projects list/search/get/articles | Figshare API | (generated endpoint) projects list | full public project surface |
| 9 | Categories, licenses, item types | Figshare API | (generated endpoint) categories list | reference lists |
| 10 | Offline search of synced articles | Printing Press framework | figshare-pp-cli search | FTS over synced articles |

### Dropped (out of scope, not stubbed)
- /account/* (OAuth), /token, /institution/hrfeed/upload, /symplectic/* (OAuth), /institutions/{id}/articles/filter-by (institution config), /altmetric/institutions (institution admin), all download endpoints (metadata only per brief).

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|-------|--------------|------------------------|------------------|
| 1 | Container file manifest | manifest | 9/10 | hand-code | Fans out article lists then per-article files with totals; no API call gives a container file inventory | Use this command for file inventories across an article, collection or project. Do NOT use it to compare versions; use 'diff-versions' instead. |
| 2 | DOI resolver | doi | 9/10 | hand-code | Parses Figshare DOIs locally, falls back to doi filter, returns article + license + files in one object | none |
| 3 | Version diff | diff-versions | 9/10 | hand-code | Diffs two versions' files (md5/size) and metadata; no API or UI diff exists | Use this command to see what changed between two versions of one article. Do NOT use it for a file inventory; use 'manifest' instead. |
| 4 | Local checksum verify | verify | 8/10 | hand-code | Joins deposit md5s with local hashing of a directory | none |
| 5 | Name-resolved finder | find | 8/10 | hand-code | Resolves category/license/item-type names to IDs, then searches and strips highlight HTML | Use this command for live, filtered Figshare searches by human-readable category, license or item-type names. Do NOT use it to query locally synced data offline; use 'search' instead. For raw ID-based API search use 'articles search'. |
| 6 | License/reuse audit | reuse-check | 7/10 | hand-code | Cross-item license + embargo + confidentiality audit with a policy exit code | Use this command to check licenses and access restrictions across items. Do NOT use it for file sizes; use 'manifest' instead. |
| 7 | Citation export | cite | 7/10 | hand-code | Formats BibTeX/RIS/APA/CSL-JSON from article metadata for many IDs | none |

Hand-code count: 7. Spec-emits: 0 transcendence rows. Stubs: none.
