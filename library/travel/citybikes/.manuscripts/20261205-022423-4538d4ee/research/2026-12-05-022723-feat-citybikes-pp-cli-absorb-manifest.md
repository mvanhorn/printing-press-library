## Absorb Manifest

Sources: CityBikes API v2 docs (https://api.citybik.es/v2/), python-citybikes (https://github.com/eskerda/python-citybikes, 12 stars, official thin client), pybikes (https://github.com/eskerda/pybikes, upstream scraper library, not a consumer client).

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | List all networks | python-citybikes Client.networks / API | (generated endpoint) networks list | --fields passthrough, --json/--select/--csv, syncable into the local store |
| 2 | Get one network with stations | python-citybikes Network / API | (generated endpoint) networks get | field filtering, agent output |
| 3 | Field filtering (?fields=) | API docs | (behavior in citybikes-pp-cli networks list) --fields flag | passes through to the API on both endpoints |
| 4 | Station list for a network | python-citybikes Network.stations | citybikes-pp-cli stations | flat rows, sort by bikes/docks/name, name filter, min-bikes/min-docks |
| 5 | Offline network search | framework | (behavior in citybikes-pp-cli sync) sync --resources networks then search --type networks | offline full-text search over the network catalog, saves rate-limited calls |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|------------------|
| 1 | Nearest bike or dock | nearest | 10/10 | hand-code | Picks the nearest network by centroid from the /v2/networks list (local store when synced), then one /v2/networks/{id} call ranks stations (and vehicles with --vehicles) by haversine distance with --dock/--min/--radius/--ebike filters | Brief workflow #3; no wrapper does geo | Use this command to rank stations by distance from a point. Do NOT use it to list a known network's stations sorted by availability; use 'stations' instead. |
| 2 | Structured network finder | networks find | 9/10 | hand-code | Filters the network list on location.city/country, company[], gbfs_href, ebikes, optional centroid distance sort | Brief workflow #1 | Use this command for structured filters (city, country, company, proximity, gbfs, ebikes). Do NOT use it for free-text matching; use 'search --type networks' instead. |
| 3 | Network health summary | summary | 8/10 | hand-code | One /v2/networks/{id} call; totals bikes, docks, stations, empty/full stations, e-bikes, utilization %, stale stations | Brief workflow #4 | none |
| 4 | Trip check | trip | 7/10 | hand-code | One /v2/networks/{id} call for the network nearest the origin; closest pickup with free_bikes >= N near origin and closest dropoff with empty_slots >= N near destination | Persona-derived from workflows #2/#3 | Use this command when you need both a pickup bike near the origin and a free dock near the destination. Do NOT use it for a single-point lookup; use 'nearest' instead. |
| 5 | Station history | history | 6/10 | hand-code | Reads local station_snapshots rows written by stations, nearest, trip, summary; prints time series or median per hour of day | Brief workflow #5, data layer | none |

### Stubs
None.

### Gate decision
Approved full manifest (5 absorbed + 5 transcendence, 6 hand-code commands: stations, networks find, nearest, summary, trip, history). Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Read-only only; no keys or paid features involved.
