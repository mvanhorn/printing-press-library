## Absorb Manifest

Ecosystem tools found: NLM autocomplete-lhc JS widget (lhncbc/autocomplete-lhc, consumes /api/<table>/v3/search), NLM FHIR ValueSet $expand over the same tables (clinicaltables.nlm.nih.gov/fhir), the official per-table web demos, and ad-hoc Python/R snippets (no maintained CLI or MCP server exists for this service). Features below are the union of what those offer.

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | ICD-10-CM autocomplete search | autocomplete-lhc demo | (generated endpoint) icd10cm | Named-field JSON, table output, --select |
| 2 | ICD-11 search | apidoc demo | (generated endpoint) icd11 | Named fields incl. type |
| 3 | ICD-9-CM diagnoses / procedures search | apidoc demo | (generated endpoint) icd9cm-dx / icd9cm-sg search | Legacy code crosswalk lookups |
| 4 | LOINC questions/forms search with type filter | apidoc demo | (generated endpoint) loinc search | --type question/form/form_and_section |
| 5 | LOINC answer list for a question | loinc_answers endpoint | (generated endpoint) loinc answers | Named answer rows |
| 6 | LOINC form definition | loinc_form_definitions endpoint | (generated endpoint) loinc form | Full LHC-Forms JSON |
| 7 | RxTerms drug search with strengths/forms/RXCUIs | autocomplete-lhc RxTerms demo | (generated endpoint) rxterms | ef extra fields mapped per record |
| 8 | Drug ingredient search | apidoc demo | (generated endpoint) drug-ingredients | |
| 9 | Consumer conditions / procedures search | apidoc demo | (generated endpoint) conditions / procedures search | ICD-10 crosswalk via ef |
| 10 | HPO phenotype search | apidoc demo | (generated endpoint) hpo | |
| 11 | HCPCS search | apidoc demo | (generated endpoint) hcpcs | |
| 12 | UCUM unit search | apidoc demo | (generated endpoint) ucum | |
| 13 | NPI individual / organization search | apidoc demo | (generated endpoint) npi-idv / npi-org search | |
| 14 | Genes (HGNC), NCBI genes, SNPs, ClinVar variants, RefSeqs, cytogenetic locations, star alleles, HLA, genetic disease names, dbVar, COSMIC search | apidoc demos | (generated endpoint) genes / ncbi-genes search / snps search / variants search / refseqs search / cytogenetic-locs search / star-alleles search / hla search / disease-names search / dbvar search / cosmic search / cosmic-struct search | One CLI for all genomics tables |
| 15 | Shared search params terms/maxList/count/offset/q/df/sf/cf/ef | every table | (behavior in nlm-clinical-tables-pp-cli icd10cm) flags on every table search | Validated flags, pagination |
| 16 | Positional array -> named records | none (callers hand-map) | (behavior in nlm-clinical-tables-pp-cli icd10cm) response mapping | {total, items:[{code, fields..., extra...}]} |
| 17 | FHIR ValueSet $expand | NLM FHIR server | (stub) dropped: same data as search; FHIR output not in scope | |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|-------|--------------|------------------------|------------------|
| 1 | Cross-table find | find | 8/10 | hand-code | Parallel fan-out across tables with per-table field mapping and grouped named hits | Use this command to search free text across several code systems at once. Do NOT use it when you already have a code; use 'resolve' (known table) or 'identify' (unknown table) instead. |
| 2 | Batch resolve | resolve | 8/10 | hand-code | Per-table code-field knowledge, dot normalization, batch input, unknown flagging with exit codes | Use this command when you know the code system and have one or many codes to name or validate. Do NOT use it for free-text phrases; use 'find'. Do NOT use it when the code system is unknown; use 'identify'. |
| 3 | Code-system identify | identify | 7/10 | hand-code | Code-shape detection plus targeted exact-match probes across candidate tables | Use this command when you have a code but don't know its code system. Do NOT use it when the table is known; use 'resolve'. Do NOT use it for free text; use 'find'. |
| 4 | LOINC question expand | loinc expand | 8/10 | hand-code | Chains question search to /loinc_answers per hit | Use this command to go from a question phrase or LOINC number to code plus answer list in one step. Do NOT use it for a full form or panel definition; use 'loinc form'. |
| 5 | RxTerms expand | rxterms expand | 8/10 | hand-code | Zips parallel ef arrays into one row per strength with RXCUI | none |
| 6 | Table registry | tables | 7/10 | hand-code | Embedded registry of every table's version, code field, defaults and fields; no registry endpoint exists | none |
| 7 | Value-set builder | codeset | 7/10 | hand-code | Auto-pages the 7,500 window, dedupes, prefix-filters, and warns on truncation | Use this command to pull a complete list of codes under a prefix or matching a term set. Do NOT use it to name a known list of codes; use 'resolve'. |
| 8 | ICD-9/term to ICD-10 crosswalk | crosswalk | 6/10 | hand-code | Joins conditions/procedures ICD-10 crosswalk fields with icd9cm_dx naming (low-confidence: partial coverage, not CMS GEMs) | Use this command to map a legacy ICD-9 code or consumer condition name to suggested ICD-10-CM codes. Do NOT use it for general multi-table text search; use 'find'. |

### Stubs
None. Row 17 (FHIR $expand) is dropped, not stubbed.

### Gate decision
Approve - generate now. Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2: accepted the recommended shipping scope (read-only, keyless; nothing dropped for paid plans or keys).
