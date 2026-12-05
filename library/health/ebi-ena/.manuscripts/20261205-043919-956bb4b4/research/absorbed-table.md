### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Warehouse search with ENA query language | ENA Portal API /search, pysradb search | (generated endpoint) search search | JSON by default (API defaults to TSV), --fields, --limit, --data-portal, --select, agent output |
| 2 | Count rows matching a query | ENA Portal /count | (generated endpoint) count count | Typed integer JSON, pairs with search for dataset sizing |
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
