# EBI ENA Portal CLI Absorb Manifest

Decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Scope: read-only; dropped POST /files (download script generator), GET /doc (PDF), POST duplicates of search/count; no auth (basicAuth only for private submitter data).

Source tools: ENA Portal API, enaBrowserTools (enasequence/enaBrowserTools), pysradb (saketkc/pysradb), ffq (pachterlab/ffq), nf-core fetchngs.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Warehouse search with ENA query language | ENA Portal API /search, pysradb search | (generated endpoint) records search | JSON by default (API defaults to TSV), --fields, --limit, --data-portal, --select, agent output |
| 2 | Count rows matching a query | ENA Portal /count | (generated endpoint) records count | Typed integer JSON, pairs with search for dataset sizing |
| 3 | List result types (data sets) | ENA Portal /results | (generated endpoint) results list | JSON, record counts and last-updated per type |
| 4 | Returnable fields per result type | ENA Portal /returnFields, enaBrowserTools | (generated endpoint) return-fields list | JSON field catalog, cacheable locally |
| 5 | Searchable fields per result type | ENA Portal /searchFields | (generated endpoint) search-fields list | JSON with field types for building queries |
| 6 | File report (FASTQ/submitted/SRA FTP links) for an accession | ENA /filereport, ffq, pysradb, nf-core fetchngs | (generated endpoint) filereport get | Metadata and FTP URLs only, no download; JSON |
| 7 | File report row count | ENA /filereportcount | (generated endpoint) filereport count | Size a manifest before pulling it |
| 8 | Linked records between data types | ENA /links/{dataType} | (generated endpoint) links get | study->sample->run walks, JSON, offset paging |
| 9 | Record relations / taxonomy hierarchy | ENA /relations | (generated endpoint) relations get | Taxon lineage and related records as JSON |
| 10 | Controlled vocabulary values for a field | ENA /controlledVocab | (generated endpoint) controlled-vocab list | Discover valid library_strategy, instrument_platform values |
| 11 | Accession types usable in a query for a result | ENA /accessionTypes | (generated endpoint) accession-types list | Guides includeAccessionType filters |
| 12 | Offline search over saved results | none (new) | (behavior in ebi-ena-pp-cli sync) local SQLite store of synced result catalogs | Works offline, composable with search/sql |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|------------------|
| 1 | Run FTP manifest and samplesheet | runs-for <accession...> --as manifest|samplesheet|md5 | 9/10 | hand-code | GET /filereport result=read_run with run_accession,library_layout,fastq_ftp,fastq_md5,fastq_bytes,submitted_ftp; splits paired-end cells, totals bytes, emits samplesheet; no download | Brief workflow 2; ffq/pysradb/fetchngs table stakes | Use this command to get FASTQ/submitted FTP links, md5s, sizes or a samplesheet for a study/sample/experiment/run. Do NOT use this command to identify what an accession is; use 'resolve' instead. Do NOT use it for metadata completeness; use 'audit' instead. |
| 2 | Field and query lint | fields check <result> --fields csv --query q | 8/10 | hand-code | GET /returnFields, /searchFields, /controlledVocab; validates fields and query field names/vocab values with nearest-name suggestions; non-zero exit on failure | Brief workflow 4; thesis | none |
| 3 | Facet tally | tally <result> --query q --by field | 8/10 | hand-code | GET /controlledVocab then GET /count per value plus base count; sorted table with unmatched remainder | Brief workflow 3 | none |
| 4 | Accession resolver | resolve <accession...> | 7/10 | hand-code | Embedded INSDC prefix rules then GET /search on the matching result type with includeAccessions | Brief workflow 5 | Use this command to identify what an accession is and fetch its core record. Do NOT use this command for FASTQ/FTP links; use 'runs-for' instead. |
| 5 | Metadata completeness audit | audit <study-or-query> --result sample|read_run | 6/10 | hand-code | GET /search with curated key fields; per-field fill rate, distinct counts, missing accessions | Brief users: curators, dataset builders | Use this command to check how complete a study's sample/run metadata is. Do NOT use this command for file links; use 'runs-for' instead. |

Stubs: none.
