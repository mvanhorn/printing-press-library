# CDC Open Data CLI Brief

## API Identity
- Domain: data.cdc.gov, the CDC open data portal, hosted on Tyler Technologies' Socrata platform. Two keyless JSON surfaces on one host: SODA 2.x resource endpoints (`/resource/{4x4}.json` with SoQL `$select/$where/$order/$group/$limit/$offset/$q`) and the Socrata Discovery (catalog) API proxied at `/api/catalog/v1` (search, domain_categories, domain_tags). Dataset metadata (columns, types, descriptions, update times) at `/api/views/{4x4}.json`.
- Users: epidemiologists, public health analysts, journalists, students, data engineers building health dashboards, and agents answering "what does CDC say about X" questions.
- Data profile: ~1,500+ public datasets in 57 domain categories (NNDSS 295, NCHS 290, NIOSH 181, Vaccinations 93, Public Health Surveillance 74 ...). Row counts from a few hundred to millions. Many weekly-refreshed surveillance tables.
- Homepage: https://data.cdc.gov/ (evidence: live probe 2026-12-05, catalog returns domain data.cdc.gov results).
- Data sources: none (single service).

## Reachability Risk
- Low. All probes keyless and 200 on 2026-12-05: `/resource/9bhg-hcku.json?$limit=2`, `/api/views/xkb8-kh2a.json`, `/api/catalog/v1?domains=data.cdc.gov&search_context=data.cdc.gov&q=overdose`. Unauthenticated clients are throttled by Socrata (shared IP pool limits; app token optional via `X-App-Token`). CLI must not require a token; dogfood should pace requests.
- Malformed SoQL returns HTTP 400 JSON `{"code":"query.compiler.malformed","error":true,"message":...}`; surface the message.
- Probe-safe endpoint used: GET /resource/9bhg-hcku.json?$limit=2

## Top Workflows
1. Find datasets: "what CDC data exists on overdose / measles / vaccination" -> catalog search filtered to data.cdc.gov, optionally by category or tag, ranked by relevance or popularity.
2. Inspect a dataset: name, description, update cadence, row count, and the column list with field names and types, so a SoQL query can be written correctly.
3. Query rows with SoQL: select/where/order/group/limit with JSON, CSV, or table output; aggregate (count/sum by state, year).
4. Curated shortcuts for well-known datasets (verified live IDs): provisional COVID-19 deaths (9bhg-hcku), drug overdose deaths (xkb8-kh2a), NNDSS weekly surveillance (x9gk-5huc), leading causes of death (bi63-dtpu), weekly deaths by state and cause 2020-2023 (muzy-jte6), PLACES county data (swc5-untb).
5. Freshness: which datasets were updated recently / since a date.

## Table Stakes
- Catalog search with category, tag, type filters and paging (Socrata Discovery API).
- Dataset metadata and column schema.
- Row query with SoQL clauses and paging.
- Category and tag listing for the domain.
- Competitors: RSocrata (R, CRAN), sodapy (Python, PyPI, archived), soda-js (npm), `socrata-cli` hobby projects. None is a CDC-focused agent-native CLI; sodapy is archived.

## Data Layer
- Primary entities: datasets (catalog results), columns (per dataset).
- Sync cursor: catalog `updatedAt` / `data_updated_at`.
- FTS/search: local FTS over dataset names and descriptions after `sync`, so offline `search` works.

## Product Thesis
- Name: cdc-data (`cdc-data-pp-cli`)
- Why it should exist: CDC data is public but discovering the right 4x4 dataset ID and its exact column names before writing SoQL is the friction point. One CLI does find -> describe columns -> query, with curated shortcuts for the datasets people actually ask about and agent-friendly JSON.

## Build Priorities
1. Catalog search + categories + tags (Discovery API), dataset metadata/columns (views API), SoQL row query (resource API).
2. `describe` (columns + types + row count) and `query` composing SoQL with friendly flags.
3. Curated shortcuts: `overdose`, `covid-deaths`, `nndss`, `leading-causes`, `weekly-deaths`, `places` with common filters (state, year).
4. `recent` freshness listing and `count` aggregate helper.
