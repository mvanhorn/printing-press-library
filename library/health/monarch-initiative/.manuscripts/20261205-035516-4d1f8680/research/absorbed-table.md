### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Entity lookup by CURIE | monarch-py `monarch entity` | (generated endpoint) entity get | --json/--select, local cache, MCP tool |
| 2 | Association query (subject/object/category/predicate filters) | monarch-py `monarch associations` | (generated endpoint) association list | typed filters, paging, --csv |
| 3 | Association table for an entity by category | Monarch web UI tables | (generated endpoint) entity association-table | agent-shaped JSON, --select |
| 4 | Association summary/facets for an entity | Monarch web UI | (generated endpoint) entity summary | grouped counts |
| 5 | Full-text search with category/taxon facets | monarch-py `monarch search` | (generated endpoint) search | facet flags, --select |
| 6 | Autocomplete | monarch-py `monarch autocomplete` | (generated endpoint) autocomplete | fast CURIE resolution |
| 7 | Histopheno body-system breakdown | monarch-py `monarch histopheno` | (generated endpoint) histopheno get | JSON/CSV |
| 8 | Ontology mappings (SSSOM) | monarch-py `monarch mappings` | (generated endpoint) mappings | filters by predicate/justification |
| 9 | Semsim compare two termsets | monarch-py `monarch compare` | (generated endpoint) semsim compare | metric/directionality flags |
| 10 | Semsim search (phenotype profile -> entities) | monarch-py semsim search | (generated endpoint) semsim search | group/limit flags |
| 11 | Semsim autocomplete | Monarch web phenotype explorer | (generated endpoint) semsim autocomplete | |
| 12 | Text annotation / grounding to ontology terms | Monarch web text annotator | (generated endpoint) annotate / ground | read-only GET form |
| 13 | Case/disease/ortholog phenotype grids | Monarch web phenogrid | (generated endpoint) entity grids | JSON matrix |
| 14 | KG version / releases / source versions | Monarch web about | (generated endpoint) version / releases / sources | provenance for reproducibility |
| 15 | Monarch MCP disease/phenotype lookups | rguyton/monarch-mcp | (behavior in monarch-initiative-pp-cli mcp) every read command mirrored as MCP tool | read-only annotations |
