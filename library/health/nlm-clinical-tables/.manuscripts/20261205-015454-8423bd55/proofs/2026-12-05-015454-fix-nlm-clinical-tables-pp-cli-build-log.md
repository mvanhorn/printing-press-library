Manifest transcendence rows: 8 planned, 8 built. Phase 3 will not pass until all 8 ship.

# nlm-clinical-tables-pp-cli build log

## Built
- Priority 0/1: generator emitted 26 promoted table search commands (icd10cm, icd11, icd9cm-dx, icd9cm-sg, rxterms, drug-ingredients, conditions, procedures, hpo, hcpcs, ucum, npi-idv, npi-org, genes, ncbi-genes, snps, variants, refseqs, cytogenetic-locs, star-alleles, hla, disease-names, dbvar, cosmic, cosmic-struct) plus loinc search/answers/form, all with terms/max-list/count/offset/q/df/sf/cf/ef.
- New package internal/nlm: 26-table registry (path, version, code field, default df/sf, extra fields), PrepareParams (fills registry df/sf when the caller omits them), Normalize/NormalizeBody (positional [total, codes, extra, display, code_systems] -> {table,total,returned,total_capped,items[]} with named fields), code-shape detection, exact-match variants. Table-driven tests.
- Client patch (internal/client/client.go GetWithHeaders/GetWithHeadersNoCache): PrepareParams before the request, NormalizeBody after (cache stores the raw body).
- data_source.go patch: named-envelope metadata keys so empty results do not write a bogus cache row.
- Priority 2 (all 8 transcendence rows): find, resolve, identify, loinc expand, rxterms expand, tables, codeset, crosswalk. Tests in internal/cli/nlm_logic_test.go.

## Deferred / known
- FHIR ValueSet $expand dropped (manifest row 17).
- loinc answers: generic write-through cache prints a stderr warning (answers have no id field); live output unaffected.
- No skipped body fields (all GET).

## Generator limitations found
- Documented sf default for icd10cm is "code", so a word search returns 0 unless sf includes name; fixed via registry sf defaults.
- Live df order for npi_idv differs from docs; fixed by always sending df explicitly.
