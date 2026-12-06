## Absorb Manifest

Ecosystem tools found: NLM autocomplete-lhc JS widget (lhncbc/autocomplete-lhc, consumes /api/<table>/v3/search), NLM FHIR ValueSet $expand over the same tables (clinicaltables.nlm.nih.gov/fhir), the official per-table web demos, and ad-hoc Python/R snippets (no maintained CLI or MCP server exists for this service). Features below are the union of what those offer.

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | ICD-10-CM autocomplete search | autocomplete-lhc demo | (generated endpoint) icd10cm search | Named-field JSON, table output, --select |
| 2 | ICD-11 search | apidoc demo | (generated endpoint) icd11 search | Named fields incl. type |
| 3 | ICD-9-CM diagnoses / procedures search | apidoc demo | (generated endpoint) icd9cm-dx search / icd9cm-sg search | Legacy code crosswalk lookups |
| 4 | LOINC questions/forms search with type filter | apidoc demo | (generated endpoint) loinc search | --type question/form/form_and_section |
| 5 | LOINC answer list for a question | loinc_answers endpoint | (generated endpoint) loinc answers | Named answer rows |
| 6 | LOINC form definition | loinc_form_definitions endpoint | (generated endpoint) loinc form | Full LHC-Forms JSON |
| 7 | RxTerms drug search with strengths/forms/RXCUIs | autocomplete-lhc RxTerms demo | (generated endpoint) rxterms search | ef extra fields mapped per record |
| 8 | Drug ingredient search | apidoc demo | (generated endpoint) drug-ingredients search | |
| 9 | Consumer conditions / procedures search | apidoc demo | (generated endpoint) conditions search / procedures search | ICD-10 crosswalk via ef |
| 10 | HPO phenotype search | apidoc demo | (generated endpoint) hpo search | |
| 11 | HCPCS search | apidoc demo | (generated endpoint) hcpcs search | |
| 12 | UCUM unit search | apidoc demo | (generated endpoint) ucum search | |
| 13 | NPI individual / organization search | apidoc demo | (generated endpoint) npi-idv search / npi-org search | |
| 14 | Genes (HGNC), NCBI genes, SNPs, ClinVar variants, RefSeqs, cytogenetic locations, star alleles, HLA, genetic disease names, dbVar, COSMIC search | apidoc demos | (generated endpoint) genes search / ncbi-genes search / snps search / variants search / refseqs search / cytogenetic-locs search / star-alleles search / hla search / disease-names search / dbvar search / cosmic search / cosmic-struct search | One CLI for all genomics tables |
| 15 | Shared search params terms/maxList/count/offset/q/df/sf/cf/ef | every table | (behavior in nlm-clinical-tables-pp-cli icd10cm search) flags on every table search | Validated flags, pagination |
| 16 | Positional array -> named records | none (callers hand-map) | (behavior in nlm-clinical-tables-pp-cli icd10cm search) response mapping | {total, items:[{code, fields..., extra...}]} |
| 17 | FHIR ValueSet $expand | NLM FHIR server | (stub) dropped: same data as search; FHIR output not in scope | |
