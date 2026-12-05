# Digitraffic (Finland) CLI Brief

## API Identity
- Domain: Finnish national transport open data (Fintraffic Digitraffic): rail, road, marine.
- Users: commuters and travellers in Finland, transport/logistics analysts, maritime watchers, developers building dashboards, agents answering "is my train late / is the road icy / where is that ship".
- Data profile: live, high-churn telemetry (train timetable rows with actual times, AIS positions every few seconds, road weather every few minutes) plus slow-moving metadata (stations, operators, weather stations, cameras, ports, vessels).
- Homepage: https://www.digitraffic.fi/en/ (official Fintraffic service; docs pages for railway/road/marine traffic link to the Swagger UIs).
- Data sources: one provider (Fintraffic), three hosts sharing one convention:
  - Rail: https://rata.digitraffic.fi (OpenAPI 3.0.1 at /swagger/openapi.json)
  - Road: https://tie.digitraffic.fi (OpenAPI 3.0.1 at /swagger/openapi.json)
  - Marine: https://meri.digitraffic.fi (OpenAPI 3.0.1 at /swagger/openapi.json)
  - Weathercam images: https://weathercam.digitraffic.fi/<presetId>.jpg (public image host documented in the road weathercam API description)

## Reachability Risk
- None. All three hosts answered 200 to keyless GET probes on 2026-12-05 (live-trains/station/HKI, compositions, weathercam station, ais locations, port-call visits, weather station data).
- Policy: clients must send a `Digitraffic-User` header (app identifier) and `Accept-Encoding: gzip`; rate limits are per-IP (documented ~60 req/min per endpoint for heavy feeds). Strict query validation: unknown query params return 400 ("Illegal query parameter name").
- Probe-safe endpoint used: GET /api/v1/metadata/operators (rata).

## Top Workflows
1. Station board: departures/arrivals at a station (e.g. HKI) with live estimates, delays, track, cancellations (`live-trains/station/{station}`).
2. Train status: one train today (`trains/latest/{n}` or `trains/{date}/{n}`), its composition (cars, locomotives, services), and its GPS location.
3. Road conditions: road weather station data, weathercam images near a place, active traffic announcements and roadworks.
4. Marine: vessel positions (AIS) by MMSI or recent window, vessel metadata, port calls and visits for a port (FIHEL, FITKU...).
5. Lookups: station short codes, operators, ports, causes of delay (category codes).

## Table Stakes
- Station-code lookup by name (HKI = Helsinki asema), stations listing.
- Station board with filters for departing/arriving counts and train categories.
- Train by number and date, with delay computed from scheduled vs actual/estimate.
- Traffic restriction and trackwork notifications for rail.
- Weather station data and camera image URLs.
- AIS latest location by MMSI; port visits.
- JSON output for agents; compact tables for humans.

Competitors: the official web apps (junalahdot.fi, liikennetilanne.fintraffic.fi, Fintraffic "Junat" mobile apps), community libs `digitraffic` (PyPI), and `node-digitraffic`; none offers one cross-mode CLI for agents.

## Data Layer
- Primary entities: stations (rail metadata), operators, weather stations, weathercam stations, ports (locodes), vessels (AIS metadata).
- Sync cursor: none needed for metadata (full refresh is cheap); live data is fetched on demand.
- FTS/search: station name search (rail stations ~600 rows), weather station / camera names, port names, vessel names.

## Product Thesis
- Name: digitraffic-fi-pp-cli ("Digitraffic Finland")
- Why it should exist: one keyless, agent-friendly CLI over all three Fintraffic transport feeds, with friendly lookups (station names to codes, delay math) that the raw API leaves to the caller.

## Build Priorities
1. Rail: live station board, train by number/date, compositions, train locations, stations/operators metadata, traffic restriction + trackwork notifications.
2. Road: weather stations + data, weathercam stations + data, traffic announcements/roadworks/weight restrictions, TMS stations + data.
3. Marine: AIS vessels/locations (latest by MMSI), port-call visits and ports, winter navigation.
4. Novel: `board` (station board with delay minutes and name lookup), `train` status combining schedule + composition + location, `stations search` local name search.
