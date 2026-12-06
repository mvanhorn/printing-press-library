# postcodes.io CLI Brief

## API Identity
- Domain: UK postcode geocoding and administrative geography (ONS Postcode Directory, OS Open Names, Scottish Postcode Directory).
- Users:
  - A CRM/ops analyst who gets a weekly CSV of UK customer or supplier addresses and must append lat/lon, local authority, and region before loading it into a BI tool; today they paste chunks into a spreadsheet macro hitting POST /postcodes 100 at a time.
  - A delivery/field-service dispatcher who needs "which of our depots is closest to this postcode" and drive-radius checks for new jobs several times a day.
  - A checkout/forms developer debugging why customers' postcodes fail validation: malformed vs unknown vs terminated (retired) postcodes, and what the nearest valid alternatives are.
  - A civic-data / journalism researcher mapping postcodes to parliamentary constituency, ward, LSOA and NHS area for a story or a constituency-level aggregation.
  - An AI agent answering "where is X postcode / what council is it in / what's near these coordinates" inside a larger task.
- Data profile: read-only, keyless, public JSON API at https://api.postcodes.io. Responses wrap `{status, result}`; 404 body `{"status":404,"error":"Postcode not found"}`.
- Homepage: https://postcodes.io (official OpenAPI 3.1 at https://api.postcodes.io/openapi.json, served 200).
- Data sources: none (single-service CLI).

## Reachability Risk
- None. All endpoints probed live 2026-12-05 returned 200 without auth. No documented rate limit headers; be polite with bulk (100 postcodes / 100 geolocations per POST).
- Probe-safe endpoint used: GET /postcodes/SW1A2AA

## Spec notes
- Official OpenAPI (v20.0.0) lists 11 operations but omits several live documented endpoints: GET /postcodes/{p}/validate, GET /postcodes/{p}/autocomplete, GET /postcodes?lon&lat (reverse geocode), GET /outcodes?lon&lat (outcode reverse geocode), GET /outcodes/{o}/nearest, GET /places?q, POST /postcodes with `geolocations` (bulk reverse). All verified live; spec will be augmented.

## Top Workflows
1. Geocode a postcode (or a file of postcodes, bulk 100 at a time) to lat/lon + admin district, constituency, region.
2. Reverse-geocode coordinates to nearest postcodes / outcodes.
3. Validate and normalise user-entered postcodes (validate, autocomplete, terminated lookup to explain why a once-valid postcode fails).
4. Look up outcodes and OS places (towns, villages) by name.
5. Distance between two postcodes / nearest within radius.

## Table Stakes
- lookup, bulk lookup, reverse geocode, bulk reverse, nearest, validate, autocomplete, query, random, outcode lookup/reverse/nearest, place search/lookup, terminated, scotland (all in community npm/PyPI clients: postcodesio-client, @stevegoossens/postcodes.io, postcodes-io PyPI).

## Data Layer
- Primary entities: postcodes, outcodes, places.
- Sync cursor: none (no list/changes endpoint). Local cache of looked-up postcodes is useful for offline repeat lookups and search.
- FTS/search: cached postcodes by district/ward/constituency.

## Product Thesis
- Name: postcodes-io-pp-cli
- Why it should exist: no CLI or agent-native MCP wraps postcodes.io. An agent needs one command to geocode, validate, batch-enrich a CSV, compute distances, and explain bad postcodes (terminated vs malformed vs unknown).

## Build Priorities
1. Full endpoint coverage incl. the spec-omitted endpoints.
2. Bulk geocode from stdin/file with auto-chunking to 100.
3. `check`/diagnose: validate + terminated + autocomplete suggestions in one call.
4. `distance` between two postcodes (haversine on returned lat/lon).
