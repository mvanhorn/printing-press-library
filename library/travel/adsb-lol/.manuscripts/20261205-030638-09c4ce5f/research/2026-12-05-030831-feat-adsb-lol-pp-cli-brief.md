# adsb.lol CLI Brief

## API Identity
- Domain: live ADS-B aircraft tracking (readsb / ADSBExchange v2 compatible JSON)
- Users: plane spotters, OSINT researchers, journalists, home-feeder operators, aviation hobbyists, agents answering "what is flying over X"
- Data profile: live aircraft state vectors (hex, callsign, registration, type, position, altitude, speed, squawk, dbFlags), recent/full traces (readsb trace format, gzip), airport lookup by ICAO, global network stats
- Homepage: https://www.adsb.lol (evidence: api.adsb.lol/docs links it; OpenAPI info)
- Data sources: none (single service)
- Spec: official OpenAPI 3.1 at https://api.adsb.lol/api/openapi.json (linked from https://api.adsb.lol/docs)
- License: ODbL 1.0 for API and data; attribution required in README.

## Reachability Risk
- Low. Keyless tier works (verified 200 on /v2/point, /v2/mil, /v2/ladd, /v2/pia, /v2/sqk, /v2/type, /v2/callsign, /v2/closest, /api/0/airport, /0/me, /1/trace/recent).
- Quota: 500 req/day per IP keyless, plus 30s/1m/1h sub-windows; 429 with Retry-After. A burst of ~12 calls tripped the 30-second window. Dogfood must pace calls.
- Optional x-api-key header raises quota; keep optional (ADSB_LOL_API_KEY), never required.
- POST /api/0/routeset returned 201 with empty body for a live callsign: unreliable, dropped.
- /1/aircraft-data-links is a WebSocket: out of scope for a REST CLI.
- /0/my is an HTTP redirect to a map: not useful for a CLI.

## Top Workflows
1. What is flying near me / near an airport: `point <lat> <lon> <radius>` and `closest`.
2. Look up one aircraft by hex, callsign, or registration; then pull its recent trace.
3. Watch special lists: military, LADD, PIA, emergency squawks (7500/7600/7700).
4. Count/filter aircraft by type (A320, B738) worldwide.
5. Airport lookup by ICAO, then aircraft near that airport.

## Table Stakes
- All v2 lookup endpoints (point, closest, hex, callsign, reg, type, squawk, mil, ladd, pia)
- JSON output, --select, table output
- Trace fetch (recent/full) by hex
- Airport lookup

## Data Layer
- Primary entities: aircraft sightings (hex as ID), airports (icao as ID)
- Sync cursor: none (live data); store snapshots for history only. No long-cache for live positions.
- FTS/search: registration/callsign/type over stored snapshots.

## Product Thesis
- Name: adsb-lol-pp-cli
- Why it should exist: one keyless binary that answers "what is overhead / where is this plane / any emergencies right now" with agent-friendly JSON, without a browser map, plus compound commands (emergency scan, near-airport, aircraft profile with trace summary).

## Build Priorities
1. Correct generated v2 endpoints with float lat/lon (negative longitudes!) and integer radius.
2. Emergency scan (7500/7600/7700 in one command), near-airport (airport -> point), aircraft profile (hex -> live state + recent trace summary).
3. Sanitized terminal output for remote strings, quota-aware pacing, ODbL attribution in README.

## Reachability Gate
- Decision: PASS
- Evidence: GET https://api.adsb.lol/0/me -> 200 (free-quota path)
