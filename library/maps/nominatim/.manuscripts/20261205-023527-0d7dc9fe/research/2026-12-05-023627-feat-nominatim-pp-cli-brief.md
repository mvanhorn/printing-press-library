# Nominatim CLI Brief

## API Identity
- Domain: Geocoding over OpenStreetMap data. Forward search (free-form or structured address), reverse geocoding (lat/lon to address), OSM-id lookup, place details, and server status.
- Users (concrete):
  - A data journalist with a spreadsheet of 50-300 addresses (court records, inspection reports) who needs lat/lon to map them, and currently runs a geopy script with RateLimiter and re-geocodes everything when the script crashes halfway.
  - A field researcher / photographer with GPS-tagged coordinates (e.g. 45.52,-122.68) who wants "what neighborhood/city/country is this" for captions and filing.
  - An OSM mapper / self-hoster who runs their own Nominatim and checks /status freshness, looks up an OSM object by N/W/R id, and inspects details (hierarchy, linked places) when a search result looks wrong.
  - An AI agent answering "where is X" / "how far is X from Y" / "what is at this coordinate" that needs compact JSON with an open license and must not get the user's IP banned.
- Data profile: read-only, keyless. Responses are JSON (json/jsonv2/geojson/geocodejson). IDs: place_id (instance-local, unstable across servers), osm_type+osm_id (stable, e.g. N123/W5013364/R7444).
- Homepage: https://nominatim.org (project), public server https://nominatim.openstreetmap.org (OSMF). Evidence: docs at https://nominatim.org/release-docs/latest/api/Overview/, live probe /status returned software_version 5.3.0.
- Data sources: none (single service).

## Reachability Risk
- Low for occasional use. The OSMF public server enforces https://operations.osmfoundation.org/policies/nominatim/: absolute max 1 request/second, a valid identifying User-Agent (generic library UAs get 403-blocked), no bulk/systematic geocoding, no autocomplete-as-you-type, results must be cached client-side. Violators are blocked without notice.
- Live probes (serial, UA nominatim-pp-cli/0.1.0): /search?q=Eiffel+Tower returned 200 with place_id 97838275 (way 5013364); /status?format=json returned status 0 OK.
- Probe-safe endpoint: GET /status

## Top Workflows
1. Forward geocode a free-form query ("Eiffel Tower", "Golden Gate Bridge") to lat/lon + display_name, with country filter and viewbox bias.
2. Structured geocode (street/city/state/postalcode/country) for cleaner address matching.
3. Reverse geocode a coordinate (including negative lat/lon) at a chosen zoom (building/street/city/country).
4. Look up known OSM objects by id list (N/W/R prefixed), and fetch full details (hierarchy, names, extratags) for one place.
5. Geocode a small file of addresses serially at <=1 rps with a local cache, so re-runs cost zero network calls.

## Table Stakes
- geopy Nominatim geocoder (Python): geocode, reverse, structured query, country_codes, viewbox, bounded, addressdetails, language, user_agent required, RateLimiter wrapper.
- nominatim-js / node-nominatim: search, reverse, lookup.
- curl recipes in docs: format=jsonv2, polygon_geojson, extratags, namedetails, accept-language.
- Self-hosting users need to point clients at their own instance (base URL override).

## Data Layer
- Primary entities: places (keyed by osm_type+osm_id, place_id kept as attribute), query cache (request URL -> response, TTL).
- Sync cursor: none. No bulk sync: the usage policy forbids systematic downloads. Store is populated only by results the user already asked for.
- FTS/search: local search over cached places' display_name/name/category for "what have I already geocoded".

## Product Thesis
- Name: nominatim-pp-cli
- Why it should exist: geocoding from the terminal or an agent without writing a script, with the OSMF policy built in (client-side 1 rps throttle, identifying UA, response cache) and an --endpoint/base-URL switch for self-hosted instances. Distance and bbox helpers make results directly usable.

## Build Priorities
1. search (free-form + structured), reverse (float lat/lon), lookup, details, status, all read-only.
2. Policy-safe client: enforced 1 rps limiter, UA nominatim-pp-cli/<version>, on-disk response cache, configurable base URL (NOMINATIM_BASE_URL / config).
3. Transcendence: serial batch geocode from file with cache + resume, distance between two places/coords, local history search over cached results.
