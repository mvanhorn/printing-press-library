# CityBikes CLI Brief

## API Identity
- Domain: bike-share availability. CityBikes API v2 (https://api.citybik.es/v2/) is the display layer over PyBikes (https://github.com/eskerda/pybikes), which scrapes/normalizes ~815 bike-share networks worldwide (JCDecaux, PBSC, Nextbike, GBFS feeds, etc.).
- Users: commuters and travelers looking for a bike or a free dock, transit/mobility app developers, urban-mobility researchers, agents answering "is there a bike near X".
- Data profile: two read-only JSON endpoints. `GET /v2/networks` (all networks: id, name, company[], location{city,country,latitude,longitude}, href, optional gbfs_href/source/license/ebikes/scooters/system/instances) and `GET /v2/networks/{network_id}` (network + stations[] {id,name,latitude,longitude,timestamp,free_bikes,empty_slots,extra{...}} + optional vehicles[] for free-floating). Both accept `?fields=a,b,c` top-level field filtering. Unknown network id returns 404 with text body "Not Found". JSON only. Keyless.
- Homepage: https://citybik.es (docs page at https://api.citybik.es/v2/ links it; ToS asks consumers to credit CityBikes).
- Data sources: none (single-service CLI).

## Reachability Risk
- Low. Probe `GET /v2/networks?fields=id,name` returns 200 with 815 networks. Rate limit headers: `ratelimit-limit: 300`, `x-ratelimit-limit-hour: 300` (300 requests/hour per client). CLI must cache the network list locally and keep dogfood call counts small.
- Probe-safe endpoint used: GET /v2/networks?fields=id,name

## Top Workflows
1. "Which bike-share networks operate in <city/country>?" - filter the network list by city/country/company substring.
2. "How many bikes/docks are free at stations in <network> right now?" - fetch one network's stations, sort/filter by free_bikes/empty_slots, name match.
3. "Nearest stations with a bike (or a free dock) to <lat,lng>" - pick the nearest network(s) by network centroid, then rank stations by haversine distance with min-bikes/min-docks filters.
4. "Network health snapshot" - totals of bikes, empty slots, stations empty/full, ebikes, utilization percentage.
5. Track a station over time - store snapshots locally and show availability history for a station.

## Table Stakes
- List networks with field filtering (raw API parity: `--fields`).
- Get a network with its stations (raw API parity).
- JSON output, select fields, agent-friendly output.
- Python `python-citybikes` wrapper and npm `citybikes` clients offer: list networks, get network, get stations; nothing richer.

## Data Layer
- Primary entities: networks (815 rows, changes rarely), stations (per network, live), station snapshots (time series captured on each fetch/sync).
- Sync cursor: none from API; sync is a full refresh of networks plus selected networks' stations. Snapshot rows keyed by (network_id, station_id, timestamp).
- FTS/search: networks by name/city/country/company; stations by name within a network.

## Product Thesis
- Name: citybikes-pp-cli
- Why it should exist: the raw API only has two endpoints and a tight 300 req/hour limit. Every useful question (nearest bike to me, which networks exist in Spain, which stations are empty right now, is this station usually empty at 8am) needs client-side filtering, geo math, and caching. The CLI does that with one or two calls and keeps a local cache and snapshot history.

## Build Priorities
1. networks list/get (raw parity) with local caching of the network list.
2. `networks find` by city/country/company/name; `stations` list with sorting and min-bikes/min-docks filters.
3. `nearest` (lat/lng float flags, radius, min bikes/docks, auto network selection by centroid distance).
4. `summary` network health totals.
5. `sync` + `history` station snapshot history from the local store.

## Reachability Gate
- Decision: PASS
- Evidence: GET https://api.citybik.es/v2/networks?fields=id returned 200 (2026-12-05)
