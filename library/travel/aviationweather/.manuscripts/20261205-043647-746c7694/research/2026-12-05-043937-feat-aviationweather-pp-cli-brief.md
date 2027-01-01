# AviationWeather CLI Brief

## API Identity
- Domain: aviation weather and navigational reference data (NOAA/NWS Aviation Weather Center)
- Users: pilots (GA and professional), dispatchers, flight-sim and drone operators, agents answering "can I fly KSEA to KPDX this afternoon?"
- Data profile: keyless, read-only JSON/GeoJSON/text over GET. 21 paths under https://aviationweather.gov/api/data/*. METAR, TAF, PIREP, SIGMET/ISIGMET, G-AIRMET, AIRMET (Alaska), CWA, MIS, TCF, winds aloft (text), area forecasts (text), forecast discussions (text), station info, airport info (runways), navaid, fix, feature, obstacle, legacy dataserver (deprecated).
- Homepage: https://aviationweather.gov (official NOAA site; OpenAPI at https://aviationweather.gov/data/schema/openapi.yaml linked from https://aviationweather.gov/data/api/)
- Data sources: none (single service)

## Reachability Risk
- Low. Probe GET /api/data/metar?ids=KSEA&format=json returned 200 JSON (Azure Front Door, cache-control max-age=60).
- Documented limits: 100 requests/minute, access blocked when exceeded; most endpoints cap at 400 entries; 30 days of history; 204 for valid query with no data; undocumented query params are rejected with 400; docs ask for a custom User-Agent.
- Not for flight-critical use: the CLI must say so in README/SKILL/help.

## Top Workflows
1. Current conditions and forecast for one or more airports (METAR + TAF, flight category).
2. Preflight briefing for a departure/destination pair: METARs, TAFs, nearby PIREPs, active SIGMETs/G-AIRMETs.
3. Statewide/regional flight-category scan (ids=@WA or bbox) to find IFR/LIFR pockets.
4. Airport reference lookup: runways, elevation, identifiers; then crosswind for current wind.
5. Hazard checks: PIREPs for turbulence/icing near a point, SIGMETs by hazard, CWAs.

## Table Stakes
- Every spec endpoint as a typed command with JSON default output (the API itself defaults to raw text, the CLI should default to json where available).
- Multiple station ids, @state, bbox selectors; hours back; date.
- Raw METAR/TAF text available (rawOb/rawTAF) for pilots who read the codes.
- Competitors: avwx-engine / avwx.rest (Python, hosted tier is paid/keyed), python-metar (parser only), metar-taf-parser (npm parser only), ForeFlight/Garmin Pilot (apps, paid). None give an agent-native keyless CLI over the official AWC API.

## Data Layer
- Primary entities: metar observations (icaoId + obsTime), tafs (icaoId + issueTime), stations (icaoId), airports (icaoId).
- Sync cursor: none server-side; observation time for METAR history snapshots.
- FTS/search: station/airport names.
- Live data must not be response-cached beyond the API's own 60s.

## Product Thesis
- Name: aviationweather-pp-cli
- Why it should exist: one keyless binary that turns AWC's official API into agent-ready JSON plus briefing-shaped compound commands (brief, crosswind, flight-category scan) that need several calls today.

## Build Priorities
1. Clean generated surface for all non-deprecated endpoints with json default format.
2. `brief` compound command (METAR + TAF + PIREPs + SIGMETs for a set of airports).
3. `crosswind` from airport runways + current METAR wind.
4. `categories` scan by state/bbox sorted worst-first.
5. Serial pacing under 100 req/min and clear "not for flight-critical use" notice.

## Reachability Gate
- Decision: PASS
- Evidence: GET /api/data/stationinfo?ids=KSEA&format=json returned 200; probe-reachability mode standard_http (0.95).
