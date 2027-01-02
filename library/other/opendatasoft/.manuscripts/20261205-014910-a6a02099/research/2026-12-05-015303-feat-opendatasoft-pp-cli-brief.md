# Opendatasoft CLI Brief

## API Identity
- Domain: Opendatasoft (now branded Huwise) Explore API v2.1, the read API behind thousands of public open-data portals (cities, regions, utilities, governments). Same REST surface on every portal at `https://<portal>/api/explore/v2.1`.
- Users: data journalists, civic-tech developers, analysts, and agents that need tabular public data (transit, energy, demographics, budgets) without scraping.
- Data profile: catalog of datasets (metadata, fields/schema, facets, attachments) and per-dataset records queried with ODSQL (`select`, `where`, `group_by`, `order_by`, `limit`, `offset`, `refine`, `exclude`, `lang`, `timezone`). Bulk exports in csv, json, jsonl, geojson, parquet, xlsx, shp, gpx, kml, rdf, etc.
- Homepage: https://www.opendatasoft.com (docs: https://help.opendatasoft.com/apis/ods-explore-v2/, OpenAPI at https://public.opendatasoft.com/api/explore/v2.1/swagger.json)
- Data sources: none (single service, portal domain configurable)

## Reachability Risk
- None. Keyless GET probes against public.opendatasoft.com, data.opendatasoft.com (102,797 datasets), and opendata.paris.fr (488 datasets) all returned 200 JSON. Rate-limit headers show 10,000,000 calls/day anonymous on public.opendatasoft.com. Limits observed live: `limit` max 100 on /records, `offset+limit <= 10000` (use exports for more). Errors are JSON `{error_code, message}` (ODSQLError, InvalidRESTParameterError, NotFoundResource).
- The spec declares an optional `apikey` query security scheme; it is only for private datasets. This CLI is keyless only and drops apikey auth.
- Probe-safe endpoint used: GET /catalog/datasets?limit=1

## Top Workflows
1. Search a portal catalog for datasets by keyword/theme/publisher (`where=search("...")`, `refine=theme:...`) and see record counts.
2. Inspect one dataset schema: fields, types, labels, description, license, last modified, export formats.
3. Query records with ODSQL: select columns, filter, aggregate with group_by, sort, page.
4. Export a filtered result set to CSV/JSON/GeoJSON/Parquet file beyond the 10k offset cap.
5. Point the same commands at another portal (`--portal opendata.paris.fr` or env `OPENDATASOFT_BASE_URL`).

## Table Stakes
- Catalog list/search with where/refine/order_by/limit/offset (all MCP wrappers: pipeworx mcp-opendatasoft, Hug0x0/mcp-opendatasoft-universal, DCC-BS/mcp-data-bs).
- Dataset metadata + fields, records query, single record, facets, attachments, export formats, export download.
- Portal switching (every competitor treats the portal domain as a parameter).

## Data Layer
- Primary entities: datasets (catalog metadata per portal), dataset fields.
- Sync cursor: catalog pagination by offset (<=10k) ordered by modified; portals with >10k datasets use the catalog export (`/catalog/exports/json`).
- FTS/search: local FTS over dataset title, description, keywords, publisher, theme, field names/labels so an agent can find "the dataset that has a column called X" offline.

## Product Thesis
- Name: opendatasoft-pp-cli
- Why it should exist: MCP wrappers are thin endpoint mirrors without schema awareness. A CLI that knows every portal speaks the same API, validates ODSQL against the dataset schema before sending, and exports past the 10k cap gives agents a reliable way to get public data into files and answers.

## Build Priorities
1. Full spec coverage of the 16 GET endpoints with portal override.
2. Schema-aware helpers: `fields` table, field-name suggestion on ODSQL errors.
3. Aggregation helper (`stats`/group-by shortcut) and export-to-file with format choice.
4. Local catalog sync + FTS search across datasets and field names.
