# EBI ENA Portal CLI Brief

## API Identity
- Domain: European Nucleotide Archive (EMBL-EBI) Portal API, the "advanced search" warehouse over INSDC sequence records.
- Users: bioinformaticians, genomics core facilities, data curators, pipeline authors (nf-core fetchngs, ffq, pysradb users), ML dataset builders.
- Data profile: keyless, read-only public metadata. Result types: study, read_study, sample, read_run, read_experiment, analysis, assembly, sequence, coding, noncoding, wgs_set, tsa_set, taxon, environment and more. Search uses ENA query language (`tax_tree(9606) AND library_strategy="RNA-Seq"`). Responses default to TSV; JSON with `format=json`.
- Homepage: https://www.ebi.ac.uk/ena/browser/ (product), API docs https://www.ebi.ac.uk/ena/portal/api/ (Swagger UI, OpenAPI at /ena/portal/api/api-docs).
- Data sources: none (single service).

## Reachability Risk
- None. Probe `GET /results?dataPortal=ena&format=json` returned 200 with result types and record counts. OpenAPI declares optional basicAuth only for private submitter data (out of scope).
- Probe-safe endpoint used: GET /results

## Top Workflows
1. Find runs for an organism/assay: `search read_run --query 'tax_tree(9606) AND library_strategy="RNA-Seq"' --fields run_accession,fastq_ftp`.
2. Get FASTQ/submitted file FTP links for a study or run (filereport) to hand to a downloader, metadata only.
3. Count matches before pulling (count), to size a dataset.
4. Discover which fields are searchable/returnable for a result type and which controlled vocabulary values exist (library_strategy, instrument_platform).
5. Walk links between records (study -> samples -> runs) and taxonomy relations.

## Table Stakes
- pysradb / ffq / enaBrowserTools / nf-core fetchngs: accession -> metadata + fastq_ftp links; search by taxon; count.
- enaBrowserTools enaDataGet downloads files (out of scope: metadata and FTP links only).

## Data Layer
- Primary entities: result types catalog, field catalogs per result type, search result rows (keyed by primary accession).
- Sync cursor: none (warehouse search, offset/limit). Local store caches field catalogs and saved search results only.
- FTS/search: local search over cached result rows.

## Product Thesis
- Name: ebi-ena-pp-cli
- Why it should exist: one keyless agent-native CLI that turns ENA query language into JSON, defaults to JSON instead of TSV, validates fields against the live field catalog, and emits FTP manifests for runs without downloading anything.

## Build Priorities
1. search / count / filereport with JSON default and field selection.
2. results / return-fields / search-fields / controlled-vocab / accession-types discovery.
3. links and relations (taxonomy hierarchy).
4. Novel: `runs-for` (study/sample/taxon -> run FTP manifest), `fields check` (validate a field list against the catalog), `summarize` (count by a facet value list).
