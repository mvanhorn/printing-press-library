# Swiss Transport CLI Brief

## API Identity
- Domain: Swiss public transport timetable, journey planning, and real-time departures (transport.opendata.ch, run by Opendata.ch).
- Users: commuters, travellers, home-automation/dashboard builders, and AI agents that need station lookup, connections, and departure boards in Switzerland.
- Data profile: keyless, read-only JSON REST under https://transport.opendata.ch/v1. Resources: /locations, /connections, /stationboard, /trip, /formation, POST /fare (prices a connection; read-only, no account state). Official OpenAPI 3.1 at https://transport.opendata.ch/v1/openapi.json (200). Legacy Swagger 2.0 at /swagger.json covers only 3 endpoints. /openapi.json and /v1/swagger.json return 404.
- Homepage: https://transport.opendata.ch (docs at /docs.html, 200).
- Data sources: none (single-service CLI). Timetable data attribution: opentransportdata.swiss.

## Reachability Risk
- Low. Live probes 2026-12-05: /v1/locations, /v1/stationboard, /v1/connections all 200 with real-time prognosis. No fixed rate limit, but repeated identical polling every few seconds is throttled; /fare answers 503 when its upstream NOVA quota is spent, 400 for unpriceable connections, 404 when no price exists.
- The backend was rebuilt on 5 Oct 2026 (own GTFS copy + MOTIS planner); /v1 parameters and shapes unchanged. Trip ids now look like `.ojp-91-61-A.1.TA.1261.j26`.

## Top Workflows
1. Find a station id by name or by coordinate (nearest stops).
2. Plan A to B (with via, date/time, arrive-by, transport mode filter), see transfers, platforms, delays.
3. Read a departure/arrival board for a station, optionally only certain modes, including cancelled journeys.
4. Follow one train: full stop list with real-time (trip) and coach order / sectors (formation).
5. Price a connection (full and half-fare, 1st/2nd class).

## Table Stakes
- Station search, connections, stationboard (spt_cli, fahrplan, sbb-tui, mhutter/sbb, python-opendata-transport, swiss-public-transport-mcp, official /mcp server).
- via, arrival-time, date/time, limit, transportations filters; delay display; platform display.
- JSON output for scripting (none of the CLIs do this well; the official MCP returns short text).

## Data Layer
- Primary entities: stations (id, name, coordinate), stationboard snapshots (journeys + delay), connections.
- Sync cursor: none (live API). Local store holds resolved stations (name -> id cache) and favourites, plus stationboard snapshots for delay history.
- FTS/search: station name search over cached stations.

## Product Thesis
- Name: swiss-transport-pp-cli
- Why it should exist: existing CLIs are unmaintained (spt_cli 2022, mhutter/sbb 2021) and cover only 3 of the 6 current endpoints; none expose /trip, /formation, or /fare, none give agent-grade JSON, and none combine endpoints (connection + price, connection + transfer slack, board + delay summary).

## Build Priorities
1. Full endpoint coverage from the official OpenAPI 3.1 spec (locations, connections, stationboard, trip, formation, fare).
2. Agent-shaped composites: `next` (next departures A->B compact), `price` (plan then price in one step), `delays` (who is late/cancelled at a station), `transfers` (transfer slack/risk per connection), `nearby` (stops near a coordinate).
3. Local station cache + favourites so names resolve offline and repeat queries stay cheap (API asks clients to cache).
