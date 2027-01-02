# Socrata Discovery CLI Brief

## API Identity
- Domain: Open-data catalog search. The Socrata (Tyler Data & Insights) Discovery API, also called Cetera, indexes the asset catalogs of every Socrata portal: city, county, state and federal sites such as data.cityofchicago.org, data.ny.gov, data.cdc.gov and data.cms.gov.
- Users: data journalists, civic-tech developers, researchers, analysts and agents looking for a dataset before they query it. Portal admins also use it to audit their own catalog.
- Data profile: read-only, keyless JSON over `https://api.us.socrata.com/api/catalog/v1`. The optional EU host `https://api.eu.socrata.com` serves EU portals such as opendata.rdw.nl. Each result carries resource metadata (4x4 id, name, description, type, timestamps, page views, download count, column names, field names and types), classification (domain category, domain tags, custom domain metadata), metadata (domain, license), permalink, link and owner.
- Homepage: https://dev.socrata.com/docs/other/discovery (official docs page; the Apiary reference at socratadiscovery.docs.apiary.io is the linked API reference).
- Data sources: none (single service).

## Reachability Risk
- Low. All endpoints answer anonymously with HTTP 200 (probed 2026-12-05). There is no published rate limit and no rate-limit headers. `/users` returns 401 "User is not authorized to search users" and is dropped. The legacy `/domains`, `/categories` and `/tags` endpoints now return 404 `{"error":"not found"}`, so domain counts must come from search aggregation or per-domain facets.
- Hard cap: offset+limit may not exceed 10000 (error text points at deep scrolling). `scroll_id=<last 4x4 id>` pages past it, ordered by id. `resultSetSize` reports at most 10000.
- Probe-safe endpoint used: GET /api/catalog/v1?limit=1

## Live-verified surface (2026-12-05)
- `GET /api/catalog/v1`: search. Params: q, domains (comma list), search_context, categories, tags, only (dataset,map,chart,filter,file,story,href,calendar,visualization,measure,system_dataset, comma list ok), ids, names, attribution, license, column_names, provenance (official|community), parent_ids, derived, min_should_match, order (relevance, name, createdAt, updatedAt, page_views_last_week, page_views_last_month, page_views_total, each with optional " DESC"; anything else gives 400 "'x' is not a supported sort"), offset, limit, scroll_id.
- `GET /api/catalog/v1/domain_categories`: category counts, globally or for `domains=`.
- `GET /api/catalog/v1/domain_tags`: tag counts, globally or for `domains=`.
- `GET /api/catalog/v1/autocomplete?q=`: title completions with match offsets. Accepts the search filters.
- `GET /api/catalog/v1/domains/{domain}/facets`: facet counts (datatypes, categories, tags, custom metadata) for one portal.

## Top Workflows
1. Find a dataset across all portals by topic: "crime", "311", "restaurant inspections". Narrow by domain, type, category or tag, and sort by popularity or recency.
2. Profile a portal: its asset types, categories, tags, most-viewed datasets and recently updated datasets.
3. Resolve a 4x4 dataset id to its metadata: columns, owner, license, freshness and permalink. This comes before writing SODA queries.
4. Find datasets that contain a given column, such as `latitude` or `zip_code`, so they can be joined.
5. Find the same kind of dataset across many cities ("which cities publish building permits"), grouped by portal.

## Table Stakes
- Search with every catalog filter (sodapy `client.datasets()`, RSocrata `ls.socrata`, opengov-mcp-server catalog tools).
- Fetch metadata by id.
- Category and tag counts. Domain facets.
- Autocomplete.
- JSON output for scripting. Paging past 10000 with scroll.

## Data Layer
- Primary entities: catalog results (assets), keyed by resource.id (4x4).
- Sync cursor: scroll_id (the last id), per search filter set. A sync is complete only after a full scroll of that filter key.
- FTS/search: local FTS over name, description, column names and tags for offline find and column search.

## Product Thesis
- Name: socrata-discovery-pp-cli
- Why it should exist: no terminal tool covers the cross-portal catalog. sodapy and RSocrata are library calls and expose no commands. Portal search UIs cover one portal at a time. An agent-native CLI with typed filters, scroll paging, portal grouping, freshness checks and a local catalog mirror answers "where is the data and is it alive" before anyone writes a SODA query.

## Build Priorities
1. Typed search with all filters, EU host switch, and scroll pagination.
2. Get by id, categories, tags, autocomplete, facets.
3. Novel commands: portals (group a search by domain), columns (column-name search), stale (freshness audit), popular, compare portals, and an offline catalog via sync.
