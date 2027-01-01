Manifest transcendence rows: 5 planned, 5 built. Phase 3 will not pass until all 5 ship.

# alphafold-db-pp-cli build log

## Built
- Generated endpoints (spec-emits): prediction, complex, uniprot, sequence, annotations (x-data-source-strategy live).
- Absorbed hand-built (internal/cli/afdb_lookup.go): files, confidence, batch, download. Shared helpers in internal/cli/afdb.go (prediction fetch, canonical model pick, /files/ fetch with explicit User-Agent, pLDDT/AlphaMissense/PAE parsers).
- Transcendence (all hand-code): regions, missense, version-check, pae, hotspots.
- Tests: internal/cli/afdb_test.go covers segments, selections, AlphaMissense parsing, hotspot ranking (incl. negative/low-pLDDT exclusion), version classification, PAE block stats, range parsing, accession list parsing, canonical model selection, nil-vs-zero pLDDT.

## Deferred / dropped
- Absorbed row 11 (local cache/offline search) dropped after two 11->08 reworks: no list endpoint so no sync/search; generated read-through store cannot key /prediction rows.

## Generator limitations found
- `--category education` rejected by generate and publish (internal/categories enum lacks education although library/education/ exists in printing-press-library).
- Read-through store on lookup-only endpoints warns "no extractable ID field" even with x-resource-id on the path item; local lookups key by path param (accession) while rows carry modelEntityId.
- Generated unit test TestPlatformRateLimitRetriesSafeRequestAndRecordsMetadata timed out under high host load (passes on rerun).
