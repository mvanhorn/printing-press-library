# QuickGO CLI Absorb Manifest

Accepted under overnight batch authorization (2026-12-05), lane policy rev 2: agent decision. Read-only scope; API is keyless so no credential-gated features exist. Nothing stubbed.

Sources: bioservices QuickGO (Python), ToolUniverse QuickGOTool (Python), protti fetch_quickgo (R), google-deepmind science-skills quickgo_tool.py, QuickGO web UI.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | GO term lookup by id(s) | bioservices, ToolUniverse | (generated endpoint) go terms | batch ids, --select |
| 2 | GO term search | bioservices, DeepMind skill | (generated endpoint) go search | paging flags |
| 3 | Ancestors / children / descendants / paths | bioservices, ToolUniverse | (generated endpoint) go ancestors | relation filters |
| 4 | GO slim mapping | bioservices, protti | (generated endpoint) go slim | |
| 5 | ECO evidence terms lookup/search/hierarchy | bioservices | (generated endpoint) eco terms | |
| 6 | Annotation search with all filters | bioservices, ToolUniverse, protti | (generated endpoint) annotation search | every filter as a flag |
| 7 | Annotation statistics | QuickGO UI | (generated endpoint) annotation stats | |
| 8 | Co-occurring terms | QuickGO UI | (generated endpoint) annotation coterms | |
| 9 | Annotation download (GAF/GPAD/TSV) | protti, Biostars | quickgo-pp-cli annotations download | format flag, stdout streaming |
| 10 | Gene product search / lookup / target sets | bioservices | (generated endpoint) geneproduct search | target-set membership via `annotation search --target-set` (the /geneproduct/targetset/{name} endpoint returns HTTP 200 for any name, so it was dropped) |
| 11 | Term history, xrefs, constraints, guidelines, secondary ids, complete | QuickGO UI | (generated endpoint) go history | |
| 12 | Annotation extension relations + validation | QuickGO UI | (generated endpoint) ae relations | per-domain relations dropped (/ae/relations/{domain} returns {} for any input); `ae relations` lists every relation with its domain |
| 13 | JSON output + field selection | n/a | (behavior in quickgo-pp-cli go terms) global --json/--agent/--select | agent-sized payloads |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|-------|--------------|------------------------|------------------|
| 1 | Gene function profile | gene profile | 9/10 | hand-code | Pages annotations per gene, resolves the null goName via batched term lookups, groups by aspect, multi-gene TSV | Use this command for the full, name-resolved GO annotations of one or more genes. Do NOT use it for slim-level counts; use 'gene slim'. Do NOT use it for experimental vs electronic support counts; use 'gene evidence'. |
| 2 | Obsolete/secondary ID check | term check | 8/10 | hand-code | Joins batched term lookups (isObsolete, replacements) with secondary-id mapping into a cleaned list | none |
| 3 | Term lineage tree | term lineage | 7/10 | hand-code | Ancestors plus batched names rendered as a tree, with --common-with for shared ancestors | none |
| 4 | Distinct genes for a term | term genes | 7/10 | hand-code | Paged descendants-aware annotation search deduped to distinct gene products | Use this command for the distinct genes annotated to a term and its descendants. Do NOT use it for raw annotation rows; use 'annotation search'. |
| 5 | Shared terms across a gene set | gene shared | 6/10 | hand-code | Cross-gene term counting no endpoint provides | none |
| 6 | Evidence mix | gene evidence | 6/10 | hand-code | Experimental/author/curator/electronic counts per gene from ECO-root descendants hit totals | Use this command for how strongly a gene's annotations are supported. Do NOT use it for the annotations themselves; use 'gene profile'. |
| 7 | Slim summary | gene slim | 6/10 | hand-code | goUsage=slim against an embedded goslim_generic set, per-gene counts | Use this command for coarse, slim-level counts per gene. Do NOT use it for individual annotated terms; use 'gene profile'. |

Scope note (agent decision under overnight batch authorization, lane policy rev 2): two upstream endpoints that answer HTTP 200 for any input were dropped during Phase 5 dogfood; equivalents noted in rows 10 and 12.
