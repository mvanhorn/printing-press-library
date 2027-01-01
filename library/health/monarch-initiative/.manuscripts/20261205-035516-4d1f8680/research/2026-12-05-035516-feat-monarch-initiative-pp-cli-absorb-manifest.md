# monarch-initiative-pp-cli Absorb Manifest

Accepted scope: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Read-only only; POST compute endpoints (semsim compare/multicompare/search, annotate, ground, entities) dropped in favor of their GET equivalents; root / and /api dropped. No stubs.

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
| 15 | Monarch MCP disease/phenotype lookups | rguyton/monarch-mcp | (generated endpoint) monarch-initiative-pp-mcp server: every read command mirrored as an MCP tool | read-only annotations |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Phenotype differential with genes (10/10) | differential | hand-code | semsim search + per-candidate causal-gene join + optional text grounding in one call | Use this command to rank candidate diseases for a patient phenotype list. Do NOT use it to score one known disease against a patient; use 'explain-match' instead. |
| 2 | Entity dossier (9/10) | dossier | hand-code | autocomplete + entity + causal genes + phenotypes + histopheno compacted into one JSON | Use this command for a compact one-shot summary of a disease or gene. Do NOT use it for full paged association lists; use the generated entity association-table command instead. |
| 3 | Match explanation + missing-feature checklist (8/10) | explain-match | hand-code | semsim compare best matches joined with the disease phenotype table to list unmatched and missing features | Use this command to see why one disease does or does not fit a patient and which disease features to check for. Do NOT use it to find candidate diseases; use 'differential' instead. |
| 4 | Multi-disease gene panel (7/10) | gene-panel | hand-code | N association-table calls joined and deduped in-process | none |
| 5 | Batch ID crosswalk (7/10) | crosswalk | hand-code | per-ID mappings with unmapped / one-to-many flags in one table | Use this command to map many external IDs at once. Do NOT use it to browse every mapping of a single entity; use 'mappings' instead. |

Killed: overlap, models, body-map, changes, cohort-matrix, gene-differential, evidence trail, termset-check, lookup (see brainstorm).
