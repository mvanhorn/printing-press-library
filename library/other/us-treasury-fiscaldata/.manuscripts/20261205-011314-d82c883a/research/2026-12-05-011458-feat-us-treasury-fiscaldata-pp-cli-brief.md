# U.S. Treasury Fiscal Data CLI Brief

## API Identity
- Domain: U.S. federal finance open data published by the Bureau of the Fiscal Service (api.fiscaldata.treasury.gov). Keyless, read-only REST/JSON.
- Users: economists, journalists, fintech/treasury analysts, students, agents answering "what is the national debt today", "what was the CAD exchange rate on the Treasury reporting table", "how much cash is in the TGA".
- Data profile: 56 datasets, 188 tables (from the live metadata catalog GET /services/dtg/metadata/). Every table is a GET endpoint under /services/api/fiscal_service/{v1|v2}/... with a uniform query grammar: fields=, filter=field:op:value (ops lt, lte, gt, gte, eq, in), sort=-field,field, format=json|csv|xml, page[number]=, page[size]= (default 100, max 10000). Responses: {data:[...], meta:{count, labels, dataTypes, dataFormats, total-count, total-pages}, links:{self, first, prev, next, last}}. All values are strings, even numbers.
- Homepage: https://fiscaldata.treasury.gov/ (docs https://fiscaldata.treasury.gov/api-documentation/)
- Data sources: none (single-service CLI)

## Reachability Risk
- None. Live probes 2026-12-05: debt_to_penny 200 JSON, rates_of_exchange with filter/sort/fields 200, metadata catalog 200 (1.3 MB). Unknown filter fields return 404 "Not Found" (plain text), not a JSON error body; the CLI must surface that clearly.

## Top Workflows
1. Debt to the penny: latest total public debt outstanding, debt on a specific date, change between two dates.
2. Treasury reporting rates of exchange: rate for a country/currency as of a date (quarterly table; pick latest record_date <= date).
3. Average interest rates on Treasury securities by security type and month.
4. Daily Treasury Statement: operating cash balance (TGA), deposits/withdrawals; Monthly Treasury Statement receipts/outlays/deficit.
5. Discover: search the dataset catalog, list a table's fields with definitions, then query any table with filter/sort/fields/pagination.

## Table Stakes
- Every table reachable with raw filter/sort/fields/page flags (Python fiscaldata-treasury-api, jsconiers/treasury-fiscaldata-mcp, QuantGeekDev/fiscal-data-mcp, us-gov-open-data-mcp all expose generic query + a few helpers).
- Dataset discovery (MCPs list endpoints; few expose field definitions).
- Pagination through all pages, CSV/JSON output.

## Data Layer
- Primary entities: catalog (datasets, tables, fields) cached from metadata; query results for debt_to_penny, rates_of_exchange, avg_interest_rates sync-able by record_date.
- Sync cursor: record_date (all tables carry it).
- FTS/search: catalog titles/descriptions/field definitions.

## Product Thesis
- Name: us-treasury-fiscaldata-pp-cli
- Why it should exist: The incumbents are thin wrappers that make the agent memorize 188 endpoint paths and field names. This CLI ships every table as a named command, an offline-searchable catalog with field definitions, and intent commands (debt now/on/change, fx rate as-of-date) that encode the API's quirks (string numbers, quarterly FX effective dates, 404-on-bad-field).

## Build Priorities
1. Generated command for every table (188) with fields/filter/sort/page flags and page pagination.
2. catalog search / fields commands backed by the metadata endpoint.
3. debt (now, on, change), fx (rate as-of), rates (avg), cash (TGA) intent commands.
