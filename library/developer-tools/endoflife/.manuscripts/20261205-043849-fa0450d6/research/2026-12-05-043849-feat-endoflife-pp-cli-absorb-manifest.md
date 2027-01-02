# endoflife-pp-cli Absorb Manifest

Sources: hugovk/norwegianblue (Python CLI), brianprost/endoflife-mcp, ducthinh993/mcp-server-endoflife, eol-cli (PyPI), endoflife-lib (PyPI), endoflife.date web UI.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | List all products | norwegianblue `all`, brianprost/endoflife-mcp list_products | (generated endpoint) products products | --json/--select/--csv, works offline after sync |
| 2 | Product details with full release table | norwegianblue `<product>`, mcp-server-endoflife | (generated endpoint) products product | Agent JSON, color-free plain output, --select narrowing |
| 3 | One release cycle details | brianprost/endoflife-mcp get_release | (generated endpoint) products product-release | typed exit codes, offline |
| 4 | Latest release of a product | eol-cli, endoflife-lib | (generated endpoint) products product-release-latest | scriptable |
| 5 | Full dump of all products | endoflife.date /products/full | (generated endpoint) products products-full | feeds sync |
| 6 | Browse by category | endoflife.date web categories | (generated endpoint) categories products-category | offline |
| 7 | List categories | endoflife.date web | (generated endpoint) categories categories | |
| 8 | Browse by tag | endoflife.date web tags | (generated endpoint) tags products-tag | offline |
| 9 | List tags | endoflife.date web | (generated endpoint) tags tags | |
| 10 | Identifier types (purl/cpe/repology) | endoflife.date API | (generated endpoint) identifiers identifier-types | |
| 11 | Identifiers by type -> product | endoflife.date API | (generated endpoint) identifiers identifier-by-type | |
| 12 | Multiple output formats (csv/json/markdown) | norwegianblue --format | (behavior in endoflife-pp-cli products product) global --json/--csv/--plain output flags | uniform across every command |
| 13 | Find product slugs | norwegianblue product list | (behavior in endoflife-pp-cli products products) list with --select name,label,aliases | slug discovery for stack check |
| 14 | Whole-dataset snapshot | none | (behavior in endoflife-pp-cli upcoming) portfolio commands read one /products/full response (client cache 5 min, --no-cache) | one request answers every portfolio question |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Stack check (10/10) | stack check | hand-code | Batch product@version check against synced releases, version-to-cycle matching, patch lag, tiered CI exit codes | Use this command to check versions you already run. Do NOT use it to choose a target version; use 'upgrade-path' instead. |
| 2 | Upcoming EOL radar (9/10) | upcoming | hand-code | Cross-product date-window query over every synced release joined to category/tags | Use this command for upcoming lifecycle events across all products. Do NOT use it to check specific versions you run; use 'stack check' instead. |
| 3 | Upgrade path (8/10) | upgrade-path | hand-code | Ranks newer supported cycles by remaining runway with LTS preference | Use this command to choose what to upgrade to. Do NOT use it to audit current versions; use 'stack check' instead. |
| 4 | Compare cycles (8/10) | compare | hand-code | Side-by-side support windows within or across products from the local store | none |
| 5 | Identifier resolve (7/10) | resolve | hand-code | purl/cpe/repology -> product -> cycle -> status in one hop | Use this command when the input is a purl, CPE or repology id. Do NOT use it for product@version pairs; use 'stack check' instead. |
| 6 | Fresh releases (5/10) | fresh | hand-code | Cross-product recency query over releaseDate and latest.date | none |

Stubs: none. Scope limits (lane policy rev 2): read-only API, no credentials; nothing dropped for paid plans.
Approval: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Recommended shipping scope accepted in full (14 absorbed + 6 transcendence, 6 hand-code).

Revision (phase 10): the generator emitted no sync/search surface for this envelope shape ({schema_version, generated_at, total, result}); rows 13-14 re-dispositioned to existing commands. Agent decision under overnight batch authorization, lane policy rev 2.
