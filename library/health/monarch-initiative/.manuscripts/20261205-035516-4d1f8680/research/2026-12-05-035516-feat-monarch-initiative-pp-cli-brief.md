# Monarch Initiative CLI Brief

## API Identity
- Domain: biomedical knowledge graph (Monarch KG): diseases (MONDO), genes (HGNC, NCBIGene, model-organism IDs), phenotypes (HP, MP, ZP, UPHENO), associations between them, ontology mappings, semantic similarity (semsim).
- Users: clinical geneticists, rare-disease researchers, bioinformaticians, variant curation teams, AI agents doing phenotype-driven differential diagnosis.
- Data profile: read-only, keyless REST (FastAPI). Entities by CURIE, associations paged with limit/offset (total + items envelope), facets, histopheno bins, semsim termset comparisons. KG release reported by /v3/api/version (2026-12-02, API 1.32.0).
- Homepage: https://monarchinitiative.org (API docs https://api-v3.monarchinitiative.org/v3/docs; OpenAPI at https://api-v3.monarchinitiative.org/openapi.json)
- Data sources: none (single-service CLI)

## Reachability Risk
- None. All probed GET endpoints return 200 without auth (entity, search, autocomplete, association, entity association table, histopheno, semsim compare, mappings, version). CURIEs with raw colons and %3A both resolve.
- Probe-safe endpoint used: GET /v3/api/version

## Top Workflows
1. Look up an entity by CURIE (disease, gene, phenotype) with synonyms, xrefs, and association counts.
2. Find genes or phenotypes for a disease (and diseases for a gene) via typed association tables.
3. Search/autocomplete free text to a CURIE ("marfan" -> MONDO:0007947).
4. Phenotype-driven similarity: compare two HPO term sets (patient vs. disease) and search diseases matching a phenotype profile (semsim search).
5. Histopheno: body-system breakdown of a disease's phenotypes; ontology mappings (MONDO -> OMIM/Orphanet/UMLS).

## Table Stakes
- monarch-py (PyPI 1.32.0, official) ships a `monarch` CLI: entity, associations, search, autocomplete, histopheno, compare/semsim, mappings. JSON/TSV/YAML output.
- rguyton/monarch-mcp (0 stars): MCP server for disease/phenotype lookups.
- Monarch web UI (association tables, phenogrids).

## Data Layer
- Primary entities: entities (by CURIE), associations (by subject/object/category), search results.
- Sync cursor: none (KG is versioned by release; cache keyed by kg version).
- FTS/search: local FTS over cached entity names/synonyms for offline lookup.

## Product Thesis
- Name: monarch-initiative-pp-cli
- Why it should exist: single static binary, agent-native JSON, MCP surface, and compound commands (disease profile: entity + top genes + phenotypes + histopheno in one call; phenotype differential via semsim search) that the Python CLI does not combine.

## Build Priorities
1. Full GET surface from the official spec (entity, associations, search, autocomplete, histopheno, mappings, semsim compare/search, annotate/ground, grids, releases/version).
2. Novel: `profile <curie>` disease/gene dossier; `differential <HP,...>` ranked disease candidates from phenotypes.
3. Local store of fetched entities for offline lookup.
