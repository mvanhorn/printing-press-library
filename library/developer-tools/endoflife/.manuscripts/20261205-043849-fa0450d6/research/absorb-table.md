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
| 13 | Search products by name | norwegianblue fuzzy product names | endoflife-pp-cli search | FTS5 over name/label/aliases/tags |
| 14 | Offline mirror | none | endoflife-pp-cli sync | full snapshot from /products/full into SQLite |
