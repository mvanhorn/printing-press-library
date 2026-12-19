# Opendatasoft CLI Absorb Manifest

Gate decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Accepted the recommended shipping scope: read-only commands only, keyless only (apikey security dropped), no stubs.

Sources: pipeworx-io/mcp-opendatasoft (generic portal MCP), Hug0x0/mcp-opendatasoft-universal, DCC-BS/mcp-data-bs, official Explore v2.1 OpenAPI.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | List/search catalog datasets (where, refine, order_by, limit, offset) | pipeworx mcp-opendatasoft search_datasets | (generated endpoint) catalog get-datasets | --json/--select/--csv, any portal |
| 2 | Catalog facets | DCC-BS mcp-data-bs | (generated endpoint) catalog get-datasets-facets | agent output |
| 3 | Dataset metadata + fields | all MCPs get_dataset | (generated endpoint) catalog get-dataset | --select narrowing |
| 4 | Query records with ODSQL | all MCPs query_records | (generated endpoint) catalog get-records | typed flags for select/where/group_by/order_by |
| 5 | Single record | Hug0x0 universal | (generated endpoint) catalog get-record | |
| 6 | Record facets | DCC-BS | (generated endpoint) catalog get-records-facets | |
| 7 | Dataset attachments | spec | (generated endpoint) catalog get-dataset-attachments | |
| 8 | Export formats (catalog and dataset) | spec | (generated endpoint) catalog list-export-formats / list-dataset-export-formats | |
| 9 | Export records (csv/json/geojson/parquet...) | spec | (generated endpoint) catalog export-records | past the 10k offset cap |
| 10 | Catalog exports (csv/dcat) | spec | (generated endpoint) catalog export-datasets / export-csv / export-dcat | |
| 11 | Portal switching | all MCPs (domain param) | (behavior in opendatasoft-pp-cli doctor) base URL override via OPENDATASOFT_BASE_URL | one binary, any ODS portal |
| 12 | Local catalog sync + FTS | framework | opendatasoft-pp-cli sync | offline search over titles/descriptions |

Dropped: apikey auth and private datasets (needs credentials; keyless only).

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | ODSQL preflight with did-you-mean | check | hand-code | Schema-aware validation plus limit=0 probe; parses "Unknown field: X" and ranks real field names by edit distance (9/10) | Use this command to validate an ODSQL clause and get field-name suggestions before running it. Do NOT use it to return results; use 'catalog get-records' instead. |
| 2 | Cross-dataset column finder | has-field | hand-code | Local join over synced dataset fields; no endpoint searches by column (9/10) | Use this command to find datasets by column name or column type. Do NOT use it for keyword search over titles and descriptions; use 'search' instead. |
| 3 | Dataset profile | shape | hand-code | Turns 10-20 aggregate calls into one per-field shape report (counts, nulls, min/max, top values) (8/10) | Use this command to understand a dataset's columns, null rates and value distributions before querying. Do NOT use it to fetch rows; use 'catalog get-records' instead. |
| 4 | Multi-portal federated search | across | hand-code | Parallel catalog search over many portals, merged with a portal column (8/10) | Use this command to search several portals in one call. Do NOT use it for a single portal; use 'catalog get-datasets' instead. |
| 5 | Changed-since feed | changed | hand-code | Datasets modified in a window with records_count delta vs the synced store (7/10) | Use this command to list datasets updated within a time window. Do NOT use it for keyword discovery; use 'search' or 'catalog get-datasets' instead. |
| 6 | Geo radius query | near | hand-code | Auto-detects the geo field from the schema and builds within_distance ODSQL (6/10) | none |

Hand-code count: 6 of 6 transcendence features. Stubs: none.
