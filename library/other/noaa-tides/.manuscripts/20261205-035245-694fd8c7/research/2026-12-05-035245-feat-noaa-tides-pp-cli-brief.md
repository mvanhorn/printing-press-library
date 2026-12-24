# NOAA Tides & Currents CLI Brief

## API Identity
- Domain: NOAA Center for Operational Oceanographic Products and Services (CO-OPS). Two keyless read-only REST APIs on api.tidesandcurrents.noaa.gov: the Data API (`/api/prod/datagetter`, one endpoint, `product=` selects water_level, hourly_height, high_low, daily_mean, monthly_mean, one_minute_water_level, predictions, air_gap, air_temperature, water_temperature, wind, air_pressure, conductivity, visibility, humidity, salinity, currents, currents_predictions) and the Metadata API (`/mdapi/prod/webapi/stations.json`, `/stations/{id}.json`, `/stations/{id}/{datums,harcon,sensors,floodlevels,details,products,benchmarks,nearby}.json`).
- Users: recreational boaters and sailors planning departures around slack water and tide windows; surfers, kayakers, tidepoolers and fishermen picking low/high tide times; coastal engineers and researchers pulling observed vs predicted water level series (storm surge residuals) and datums; marina/harbor operators checking real-time wind and water temperature; agents answering "when is low tide at Point Reyes tomorrow".
- Data profile: ~3,500 tide-prediction stations, ~300 water-level stations, ~4,400 current-prediction stations. Time series rows `{t, v, s, f, q}`; predictions `{t, v, type H/L}`; current predictions `{Time, Velocity_Major, Type flood/ebb/slack, Depth, Bin}`; met rows `{t, v}` / wind `{t, s, d, dr, g}`.
- Homepage: https://tidesandcurrents.noaa.gov (NOAA CO-OPS public site, linked from API docs)
- Data sources: none (single service)

## Reachability Risk
- None. Probed live 2026-12-05: datagetter and mdapi return JSON with plain HTTP, no auth. Errors come as HTTP 200 with `{"error":{"message":...}}` (e.g. "Range Limit Exceeded: The size limit for data retrieval for this product is 31 days", "The station is not a valid station"). Docs ask for `application=` identifier and warn of throttling under heavy load.
- Documented per-request range limits: 1-minute data 4 days; 6-minute data (water_level, met, currents) 1 month; hourly 1 year; high_low 1 year; daily_mean/daily max-min 10 years; monthly_mean 200 years; predictions hilo 10 years, other intervals 1 year; current predictions max_slack 1 year, other intervals 1 month.

## Top Workflows
1. "When are high and low tides at station X this week?" (predictions interval=hilo, local time).
2. "What is the water doing right now?" observed water level vs predicted, latest wind/air/water temp at a station.
3. Find stations near a lat/lon or by name/state, then drill into datums, sensors, flood levels.
4. Plan around tidal currents: max flood/ebb and slack times at a current station (currents_predictions max_slack).
5. Pull long historical series (months/years of water levels) for analysis, which requires chunking under the per-product limits.

## Table Stakes
- Station list/search/nearest; station detail with datums, harmonic constituents, sensors, flood levels.
- Every datagetter product with date/range/begin+end, datum, units, time_zone, interval, bin.
- CSV/JSON output.

## Data Layer
- Primary entities: stations (synced from mdapi stations.json by type).
- Sync cursor: none (full refresh per station type).
- FTS/search: station name/state/id.

## Product Thesis
- Name: NOAA Tides & Currents (noaa-tides-pp-cli)
- Why it should exist: existing tools are library wrappers (noaa_coops in Python) or MCP servers; none chunks long ranges automatically, finds nearest stations offline, or computes surge residuals (observed minus predicted) and tide windows in one command.

## Build Priorities
1. Typed commands for every datagetter product and mdapi endpoint, with application=noaa-tides-pp-cli sent on every request.
2. Range chunking per product limits.
3. Nearest-station search over a local station store; tide windows, residuals, slack windows.
