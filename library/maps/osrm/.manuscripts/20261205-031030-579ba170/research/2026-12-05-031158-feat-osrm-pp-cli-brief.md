# OSRM CLI Brief

## API Identity
- Domain: open-source road routing engine (Open Source Routing Machine) over OpenStreetMap data. HTTP API v5 (`/{service}/v1/{profile}/{coordinates}`).
- Users: logistics/dispatch developers, GIS analysts, data scientists computing drive-time matrices, hobbyists planning trips, agents that need "how far / how long by car".
- Data profile: stateless computational API. Inputs are lon,lat coordinate lists; outputs are routes (distance m, duration s, legs, steps, geometry), matrices, snapped waypoints, matchings, trips.
- Homepage: https://project-osrm.org (docs at https://project-osrm.org/docs/v5.24.0/api/, source github.com/Project-OSRM/osrm-backend).
- Data sources: none (single service).

## Reachability Risk
- Low for the API itself; probe `GET /route/v1/driving/13.388860,52.517037;13.397634,52.529407?overview=false` returned 200 `{"code":"Ok"...}`.
- Demo server router.project-osrm.org is governed by the OSRM API usage policy: max 1 request/second, a valid identifying User-Agent, no heavy/bulk use, car (`driving`) profile only. The CLI must rate limit to 1 req/s client-side, send `osrm-pp-cli/<version>`, and make the base URL configurable so real workloads go to a self-hosted OSRM.
- URL-encoded `;` (%3B) and `,` (%2C) in the coordinates path segment are accepted (verified on table and nearest).

## Top Workflows
1. Route A to B (and via points): distance, duration, turn-by-turn steps, optional alternatives and geometry.
2. Distance/duration matrix for N points (sources/destinations subsets) for dispatch and nearest-depot questions.
3. Snap a GPS point to the nearest road (nearest, `number` candidates).
4. Map-match a GPS trace (match, timestamps, radiuses, gaps, tidy).
5. Optimize a visiting order / round trip (trip: roundtrip, source=first, destination=last).

## Table Stakes
- All five JSON services with every documented query option (bearings, radiuses, hints, approaches, exclude, snapping, skip_waypoints, alternatives, steps, annotations, geometries, overview, continue_straight, waypoints, sources, destinations, fallback_speed, fallback_coordinate, scale_factor, timestamps, gaps, tidy, roundtrip, source, destination).
- Configurable endpoint/profile (python `osrm` / `routingpy` / `osrm-client` npm all take a host).
- Human-readable distance/duration output; JSON for agents.
- Polyline input as an alternative to a coordinate list.

## Data Layer
- Primary entities: none persisted upstream. Local store is limited to the generator's response cache; computed results are not user-owned records worth syncing. No sync cursor; no FTS.

## Product Thesis
- Name: osrm-pp-cli
- Why it should exist: there is no maintained OSRM CLI. Existing access is raw curl or language SDKs (python-osrm, routingpy, osrm-client for node). A single binary with friendly coordinate parsing (lat,lon or lon,lat with negative numbers), human summaries of routes/matrices, a closest-of-N ranking, and an MCP surface lets agents and shell users answer "how far / which is closest / best order" against any OSRM server while respecting the demo server's policy.

## Build Priorities
1. Spec-driven commands for route, table, nearest, match, trip with all documented options; 1 req/s limiter; configurable base URL; User-Agent.
2. Novel: `closest` (rank candidate destinations from an origin by duration via one table call), `eta` (compact distance/duration summary for an A..B route), `directions` (readable turn-by-turn list from steps).
3. Skip `tile` (binary MVT, not useful in a terminal).

## Reachability Gate
- Decision: PASS
- Evidence: GET /nearest/v1/driving/13.388860,52.517037 returned 200
