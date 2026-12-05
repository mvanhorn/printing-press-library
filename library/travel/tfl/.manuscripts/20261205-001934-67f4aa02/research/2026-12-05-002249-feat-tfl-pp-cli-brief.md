# TfL (Transport for London) CLI Brief

## API Identity
- Domain: London public transport real-time and reference data (tube, bus, DLR, Overground, Elizabeth line, tram, river, cable car, Santander Cycles bike points, roads).
- Users: Londoners and visitors checking whether their line is running, commuters timing departures, developers and agents planning journeys, ops/data folks watching disruptions.
- Data profile: Read-only JSON over HTTPS. Mix of high-churn real-time (arrivals, line status, bike availability, disruptions) and slow reference data (lines, stop points, routes, modes, severity codes).
- Homepage: https://tfl.gov.uk (Unified API portal https://api-portal.tfl.gov.uk, docs https://api.tfl.gov.uk/)
- Data sources: none (single-service CLI)

## Reachability Risk
- Low. Live probes 2026-12-05 against https://api.tfl.gov.uk returned 200 without app_key for Line/Mode/tube/Status, StopPoint/{id}/Arrivals, BikePoint/{id}, Journey/JourneyResults, Line/Mode/{modes}/Disruption, Road/{id}/Status.
- Spec quirk: the apis.guru spec lists server https://api.digital.tfl.gov.uk, which hangs from here. The CLI must use https://api.tfl.gov.uk as base URL.
- Anonymous use is rate limited (TfL documents a low anonymous quota; registered app_key raises it to 500 req/min). The CLI should honor 429 with backoff and accept an optional TFL_APP_KEY env var as a query param, never required.
- Probe-safe endpoint used: GET /Line/Mode/tube/Status

## Top Workflows
1. "Is my line running?" - tube/overground/elizabeth status, filtered to non-Good-Service lines.
2. "When is the next train/bus?" - arrivals at a stop point, sorted by timeToStation, optionally filtered by line/direction.
3. "Get me from A to B" - journey planner with from/to as postcode, lat,lon, ICS code or stop id, summarized legs and duration.
4. "Is there a bike near me?" - bike point search/nearby with bikes, e-bikes, empty docks.
5. "What is disrupted?" - line + stop point + road disruptions across modes.

## Table Stakes
- Line status by mode and by line id, including planned works for date range.
- Arrivals per stop and per line; stop point search by name; stop lookup by lat/lon radius.
- Journey planner with modes, time, arrive/depart options.
- Bike point list/search/detail.
- Road corridor status and disruptions.
- Meta lookups: modes, severity codes, disruption categories.
- Competitors: tfl-api-wrapper (npm), tflwrapper/tfl python packages, "tube-status" style CLIs and Citymapper app. None offer an agent-native JSON CLI with local store and offline lookup of stop ids.

## Data Layer
- Primary entities: lines (id, name, mode), stop points (naptanId, commonName, lat/lon, modes, lines), bike points (id, commonName, lat/lon, NbBikes, NbEmptyDocks), line status snapshots.
- Sync cursor: none from the API; reference data refreshed by full pull (lines by mode, stop points by mode, bike points). Status snapshots appended with fetched_at for history.
- FTS/search: stop point and bike point names, so "oxford circus" resolves to 940GZZLUOXC offline without a network call.

## User Vision
- Overnight batch brief: an agent checks tube/bus line status, arrivals, journey plans, bike points and disruptions in London. Keyless, read-only.

## Product Thesis
- Name: tfl-pp-cli
- Why it should exist: TfL's API is rich but awkward (naptan ids, comma-joined ids in paths, huge nested payloads). An agent-native CLI that resolves names to ids locally, compresses status/arrivals to the fields that matter, and keeps status history is faster and cheaper for agents than raw HTTP.

## Build Priorities
1. Status: `status` (all rail modes, problems first) and per-line status, plus disruptions.
2. Arrivals: `arrivals <stop name or id>` with name resolution via local store / StopPoint/Search.
3. Journey: `journey <from> <to>` with compact leg summary.
4. Bikes: `bikes near <lat,lon>` / search with availability parsed from additionalProperties.
5. Local store + sync of lines, stop points (tube/dlr/overground/elizabeth-line/tram), bike points; status history snapshots.
