# BAN Adresse CLI Brief

## API Identity
- Domain: French national address geocoding (Base Adresse Nationale, BAN), forward + reverse + CSV batch.
- Users: data analysts and developers cleaning French address files, GIS people, agents that need lat/lon or INSEE citycode for a French address, CRM/ERP address normalization.
- Data profile: GeoJSON FeatureCollections; each feature has label, score, housenumber, street, postcode, citycode (INSEE), city, context (dept, region), type (housenumber/street/locality/municipality), BAN id (banId), Lambert-93 x/y, WGS84 point. CSV batch returns the input CSV with result_* columns appended.
- Homepage: https://adresse.data.gouv.fr (official BAN site; API doc https://adresse.data.gouv.fr/api-doc/adresse).
- Data sources: none (single service). Note host migration below.

## Host migration (decisive finding)
- api-adresse.data.gouv.fr still answers but every response carries `deprecation`/`sunset: Sat, 31 Jan 2026`, `x-api-deprecated: true`, `x-api-new-host: https://data.geopf.fr/geocodage/`, `x-api-migration: permanent`, and a notice that the URL will be decommissioned. data.gouv.fr post "L'API Adresse de la BAN est transférée à l'IGN" says the Géoplateforme service is iso-functional (search with autocomplete, reverse, csv).
- The Géoplateforme host publishes an official OpenAPI 3.1 spec: https://data.geopf.fr/geocodage/openapi.yaml (saved as research/geopf-openapi.yaml). Paths: /getCapabilities, /search, /reverse, /search/csv, /reverse/csv, /async/projects* (async batch projects).
- Decision (agent, overnight batch policy rev 2): generate from the official spec with base URL https://data.geopf.fr/geocodage; same BAN data, same params, same response shape (verified live: identical banId/id for "8 bd du port Pornichet"). Keep a base-URL override so the legacy host can still be targeted while it lives.

## Reachability Risk
- Low. Both hosts return 200 keyless. Rate limit header `ratelimit-limit: 50` (50 req/s per IP). One data.gouv.fr discussion reports errors on very partial queries ("5 rue de la r") on geopf; handle 400 "Parse query failed" cleanly.
- Probe-safe endpoint used: GET /getCapabilities, GET /search?q=paris&limit=1

## Top Workflows
1. Geocode one address to lat/lon + citycode with filters (postcode, citycode, type, lat/lon proximity bias).
2. Reverse-geocode a coordinate to the nearest address/street.
3. Batch-geocode a CSV file (choose address columns, optional postcode/citycode filter columns) and write an enriched CSV.
4. Batch reverse-geocode a CSV of lat/lon.
5. Autocomplete/typeahead for partial input; validate an address (score threshold, best vs next score gap = ambiguity).

## Table Stakes
- addok-geocode-stream (npm CLI): stream/CSV geocoding against the BAN endpoint.
- atao/BAN-Geocoder (Python): online/offline geocoding.
- MTES-MCT/bulk-geocoding-python-client: bulk CSV client.
- geopy BANFrance geocoder: single forward/reverse.
- Official adresse.data.gouv.fr/csv web tool: upload CSV, choose columns.

## Data Layer
- Primary entities: geocode results (features) keyed by query+filters; batch runs.
- Sync cursor: none (query API, no listing). Local cache of resolved queries is the useful store: re-running a CSV does not re-hit the API for already resolved rows; offline `search` over previously geocoded addresses.
- FTS/search: over cached labels/cities.

## Product Thesis
- Name: ban-adresse-pp-cli
- Why it should exist: no maintained Go/single-binary CLI for the French national geocoder; existing tools are old and still hard-code the deprecated host. This one targets the official Géoplateforme host, gives agents JSON, does CSV batch with chunking under the 50 req/s and file-size limits, and flags ambiguous matches (score vs score_next).

## Build Priorities
1. search / reverse with all BAN filters (index=address default).
2. CSV batch geocode + reverse (search/csv, reverse/csv) with column selection and chunking.
3. Validate/ambiguity check command (score + score_next gap, type).
4. Capabilities.
5. Local cache of results.
