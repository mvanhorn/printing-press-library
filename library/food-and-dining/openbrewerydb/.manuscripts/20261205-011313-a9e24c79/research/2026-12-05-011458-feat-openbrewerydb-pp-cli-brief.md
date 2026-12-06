# Open Brewery DB CLI Brief

## API Identity
- Domain: Open Brewery DB, a free, community-maintained dataset of breweries, cideries, brewpubs and bottleshops (12,753 records as of 2026-12-05, US-heavy plus ~30 other countries).
- Users: developers building beer/travel apps, data folks, travelers planning brewery visits, agents answering "breweries near X".
- Data profile: one entity (brewery). Fields: id (UUID), name, brewery_type, address_1..3, city, state_province, postal_code, country, latitude, longitude, phone, website_url, plus deprecated state/street.
- Homepage: https://www.openbrewerydb.org (docs at /documentation; API base https://api.openbrewerydb.org/v1)
- Data sources: none (single-service CLI). Bulk dataset mirror at github.com/openbrewerydb/openbrewerydb (breweries.json, 4.7 MB) is published by the same project.

## API surface (verified live 2026-12-05)
- GET /breweries: by_city, by_country, by_dist (lat,lng; ordering, not a radius), by_ids (comma list), by_name, by_state (full name), by_postal (5-digit or zip+4 with - or _), by_type (micro|nano|regional|brewpub|large|planning|bar|contract|proprietor|closed; live data also has "taproom"), page, per_page (default 50, max 200), sort (field:asc|desc; not combinable with by_dist).
- GET /breweries/{obdb-id}
- GET /breweries/random?size= (max 50)
- GET /breweries/search?query=&page=&per_page=
- GET /breweries/meta (same filters) -> {total, page, per_page, by_state, by_country, by_type}
- GET /breweries/autocomplete: now 301-redirects to /search (removed from docs). Do not ship as an endpoint; `autocomplete` command is a thin alias over search returning id+name only.
- Errors: invalid enum / per_page > 200 return 302 to the site root with HTML, not JSON; unknown id returns 404 HTML. CLI must validate inputs client-side and map these to clean errors.
- Auth: none. Rate limit header x-ratelimit-limit: 120 (per minute).

## Reachability Risk
- Low. All endpoints returned 200 JSON from plain curl. Cloudflare in front but no challenge. Docs explicitly ask bulk consumers to use the bulk files instead of paginating the API.

## Top Workflows
1. Find breweries in a city/state/postal code, filtered by type (exclude closed/planning).
2. "Breweries near me": by_dist from coordinates, with a real radius cutoff and distance shown.
3. Name search / autocomplete to resolve a brewery to its id, then fetch details.
4. Metadata: counts by state/country/type for a filter (how many micro breweries in Oregon?).
5. Random pick (optionally constrained) for "where should we go tonight".

## Table Stakes (from openbrewerydb-node, openbrewerydb (PyPI), breweries-cli (npm), openbrewerydb-mcp)
- list with all filters, get by id, random, search, autocomplete, meta; JSON output; pagination.

## Data Layer
- Primary entities: breweries.
- Sync: download the official bulk breweries.json once (project-sanctioned for bulk) into SQLite rather than paginating 64 API pages.
- FTS/search: name/city/state FTS for offline search; offline near queries via haversine over the store.

## Product Thesis
- Name: openbrewerydb-pp-cli
- Why it should exist: existing wrappers are thin endpoint mirrors with no radius search, no distance output, no open-only filter, and they leak the API's HTML-redirect error behavior. This CLI gives agents validated filters, true radius search with distances, honest errors, and an offline mirror built from the sanctioned bulk dataset.

## Build Priorities
1. Full endpoint coverage: list (all filters), get, random, search, meta.
2. `near` with --radius (km/mi) computed client-side, distance in output, open-only default toggle.
3. `sync` from bulk dataset + offline `search`/`near` over SQLite.
4. Clean client-side validation for by_type, per_page, size, postal format.

## Reachability Gate
- Decision: PASS (GET /v1/breweries/meta -> 200, probe-reachability standard_http)
