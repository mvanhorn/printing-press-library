# QuickGO CLI Brief

## API Identity
- Domain: Gene Ontology (GO) and Evidence & Conclusion Ontology (ECO) terms, GO annotations (GOA database), and gene products, served by EMBL-EBI QuickGO REST API at https://www.ebi.ac.uk/QuickGO/services
- Users:
  - A wet-lab biologist who gets a hit list from a screen (e.g. 30 UniProt accessions) and wants to know what each protein does: today they paste accessions one at a time into the QuickGO web UI and copy terms into a spreadsheet.
  - A bioinformatician writing an enrichment/annotation pipeline who scripts the REST API with requests/bioservices, re-deriving term names (annotation results return goName=null) and slim mappings each time.
  - A GO curator / annotation QA person checking which evidence codes back a gene's annotations and whether terms are obsolete or have been replaced.
  - An AI agent answering "what does gene X do" / "which human genes are involved in apoptosis" that needs compact JSON instead of 100 KB pages.
- Data profile: read-only, keyless, JSON (plus TSV/GAF/GPAD on annotation downloadSearch). Ontology ~45k GO terms; annotations in the hundreds of millions, paginated (limit up to 200 on search).
- Homepage: https://www.ebi.ac.uk/QuickGO (official EBI service; API docs at https://www.ebi.ac.uk/QuickGO/api/index.html)
- Data sources: none (single-service CLI)

## Spec
- Official Swagger 2.0: /QuickGO/services/ontology/api.json (39 paths) and /geneproduct/api.json (3 paths), found via /QuickGO/api/moduleMapping.json.
- /annotation/api.json returns 200 with an empty body (reproduced 4x). Annotation endpoints (search, stats, coterms/{id}, downloadSearch) are hand-authored from live probes: goUsage exact|descendants|slim validated (bogus -> 400 "Invalid goUsage").

## Reachability Risk
- None. All probes 200 without auth or browser headers. No published rate limit; be polite (single-threaded, small pages).
- Probe-safe endpoint used: GET /ontology/go/terms/GO:0003824

## Top Workflows
1. Look up a GO term (name, definition, synonyms, aspect, obsolete/replacement) by id.
2. Walk the hierarchy: ancestors, children, descendants, paths between terms.
3. Fetch GO annotations for a gene product (UniProt accession) filtered by aspect, evidence, taxon.
4. Find genes annotated to a term (with descendants) in a taxon.
5. Search terms / gene products by free text; map terms to a slim.

## Table Stakes
- bioservices QuickGO (Python), ToolUniverse QuickGOTool, protti fetch_quickgo (R), DeepMind science-skills quickgo_tool.py: term lookup, annotation search with goUsage/taxon/evidence filters, slims, TSV download.

## Data Layer
- Primary entities: GO terms (cache by id), annotation result pages.
- Sync cursor: none needed; on-demand cache of terms fetched.
- FTS/search: local search over cached terms.

## Product Thesis
- Name: quickgo-pp-cli
- Why it should exist: no QuickGO CLI or MCP exists; wrappers are library code. A typed, agent-native CLI with --json/--select, every documented ontology filter, and composed gene-function summaries saves writing ad-hoc scripts.

## Build Priorities
1. Full generated coverage of GO + ECO ontology endpoints and gene products.
2. Annotation search/stats/coterms/download as first-class commands.
3. Novel: gene function summary (annotations grouped by aspect with term names resolved), term lineage tree, gene-set enrichment-lite overlap.
