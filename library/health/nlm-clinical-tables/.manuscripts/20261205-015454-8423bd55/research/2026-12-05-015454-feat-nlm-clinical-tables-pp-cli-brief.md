# NLM Clinical Table Search Service CLI Brief

## API Identity
- Domain: Clinical terminology autocomplete and code lookup (NLM Lister Hill Center, "Clinical Tables").
- Users: EHR/form builders, health-data engineers, clinical informaticists, coding/billing analysts, research data managers, and agents that need to turn free text into standard codes (ICD-10-CM, ICD-11, LOINC, RxTerms, HPO, HCPCS, UCUM, NPI, genes, SNPs, ClinVar).
- Data profile: 26 read-only search tables, one uniform endpoint shape `GET /api/<table>/<v3|v4>/search` with shared params `terms` (required), `maxList`, `count`, `offset` (offset+count <= 7500), `q` (Elasticsearch query string), `df`, `sf`, `cf`, `ef`. Plus two LOINC detail endpoints: `GET /loinc_answers?loinc_num=` and `GET /loinc_form_definitions?loinc_num=`.
- Response: positional JSON array `[total, codes[], extra{field: values[]}|null, display[][] , code_systems[]?]`. Total capped at 10,000. Must be mapped to named records.
- Homepage: https://clinicaltables.nlm.nih.gov/ (official NLM service page; per-table docs at /apidoc/<table>/<ver>/doc.html).
- Data sources: none (single service).
- Auth: none. Keyless, free, "as is". Cache-Control public max-age=43200.

## Reachability Risk
- None. Live probes from this machine: icd10cm, rxterms, loinc_answers all 200 in ~0.2s. Missing `terms` returns 400 "Bad request"; unknown table returns 404 HTML.

## Top Workflows
1. Autocomplete a diagnosis phrase to ICD-10-CM codes (and code to name lookup).
2. Look up a drug in RxTerms and get strengths/forms and RXCUIs.
3. Find a LOINC lab/question code, then pull its answer list or form definition.
4. Cross-table "what is this term" search: one phrase across ICD-10-CM, ICD-11, conditions, HPO, LOINC, RxTerms at once.
5. Batch-resolve a list of codes (e.g., a claims file column of ICD-10 codes) to names, flagging unknown codes.

## Table Stakes
- Search any table with the shared params (terms, maxList, offset/count, q, sf, df, ef).
- Named-field JSON output instead of positional arrays; table and plain output.
- Exact code lookup (sf=code with q exact match).
- Pagination via offset/count up to the 7,500 window.

## Data Layer
- Primary entities: search results per table (code, display fields, extra fields).
- Sync cursor: none (search API, no change feed). A local cache of looked-up codes is useful for batch resolve.
- FTS/search: server-side; local store optional.

## Product Thesis
- Name: nlm-clinical-tables-pp-cli
- Why it should exist: The service is the fastest free way to go from free text to standard clinical codes, but its positional array responses and per-table field names make it awkward for agents. The CLI knows each table's defaults and fields, maps responses to named records, and adds cross-table search, batch code resolution, and LOINC answer/form detail.

## Build Priorities
1. `search <table> <terms>` with table registry, named-record mapping, and all shared params.
2. Per-table convenience commands generated from spec (icd10cm, icd11, loinc, rxterms, hpo, conditions, procedures, hcpcs, ucum, npi-idv, npi-org, genes, snps, variants, etc.).
3. `lookup <table> <code>` exact code resolve and `resolve` batch from stdin/file.
4. `find <terms>` cross-table fan-out.
5. `loinc answers <num>` and `loinc form <num>`; `tables` listing with defaults/fields.
