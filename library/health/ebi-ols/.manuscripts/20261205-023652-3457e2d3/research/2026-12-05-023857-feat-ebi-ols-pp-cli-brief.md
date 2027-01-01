# EBI OLS4 CLI Brief

## API Identity
- Domain: biomedical ontology lookup. EMBL-EBI Ontology Lookup Service (OLS4) indexes ~295 ontologies (GO, HP, MONDO, EFO, ChEBI, UBERON, NCIT, ...).
- Users: bioinformaticians, data curators, clinical/genomics data engineers annotating datasets with ontology terms, and agents doing term normalization.
- Data profile: read-only, keyless, CC0. JSON (HAL) responses. Paged (page/size, Spring HAL `page` object); Solr-style search (`response.numFound`, `docs`, start/rows).
- Homepage: https://www.ebi.ac.uk/ols4 (official EMBL-EBI service; docs at https://www.ebi.ac.uk/ols4/help; OpenAPI 3.1 at https://www.ebi.ac.uk/ols4/v3/api-docs).
- Data sources: none (single service).

## Reachability Risk
- None. Probe `GET /ols4/api/ontologies?size=2` returned 200 without auth. OpenAPI doc served at /ols4/v3/api-docs (106 paths incl. v1 /api and v2 /api/v2, plus LLM-embedding endpoints).
- Quirk: term/property/individual IRIs must be double URL-encoded in path segments (single-encoded returns 400, short_form returns 404). Verified: `/api/ontologies/go/terms/http%253A%252F%252Fpurl.obolibrary.org%252Fobo%252FGO_0008150` -> 200.

## Top Workflows
1. Search a term across or within ontologies (`/api/search?q=&ontology=&type=&exact=`), then pick the defining-ontology hit.
2. Resolve a CURIE (HP:0001250) to its canonical term: `/api/terms/findByIdAndIsDefiningOntology?obo_id=` (one-call, no IRI encoding).
3. Walk the hierarchy: parents/children/ancestors/descendants (and hierarchical variants incl. part_of) for a term.
4. Browse an ontology: metadata (version, counts, loaded date), roots, term listing.
5. Cross-references / mappings: `obo_xref` and `annotation.database_cross_reference` on terms; which ontologies import the same IRI (`/api/terms?iri=`).

## Table Stakes
- ontology list/get, search, suggest/autocomplete, select, term get by IRI or CURIE, parents/children/ancestors/descendants, roots, properties, individuals (from ols-client Python, ontobio, the OLS web UI, and existing OLS MCP servers).

## Data Layer
- Primary entities: ontologies (id = ontologyId), terms (id = iri; obo_id secondary).
- Sync cursor: ontologies list is small (~295) and fully syncable; terms are fetched on demand and cached.
- FTS/search: local FTS over cached ontology titles/descriptions and cached terms.

## Product Thesis
- Name: ebi-ols-pp-cli
- Why it should exist: OLS's REST surface makes agents double-URL-encode IRIs and pick between three lookup endpoints. The CLI takes a CURIE or IRI, resolves the defining ontology, encodes correctly, and gives lineage/xref views in one command with agent-friendly JSON.

## Build Priorities
1. Correct IRI double-encoding for every term/property/individual path.
2. CURIE-first `term` resolver and `lineage` (ancestor path) view.
3. `xrefs` view (mappings from obo_xref + database_cross_reference) and `where` (which ontologies contain an IRI).
4. Scope: generic ontology browsing only; GO annotations (gene products) stay with the QuickGO CLI.
