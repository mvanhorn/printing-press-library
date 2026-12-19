# TfL CLI Absorb Manifest

Accepted under overnight batch authorization (2026-12-05), lane policy rev 2: agent decision, read-only commands only, nothing requiring paid plans/credentials/keys. No stubs.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Line status by mode (tube, dlr, overground, elizabeth-line) | tfl npm `tfl tube`, gotube, tubestatus, oneill9/tfl-mcp-server | (generated endpoint) line status-by-mode | --json/--select, typed exit codes, agent output |
| 2 | Status for specific lines | jamesalexatkin/tfl-cli, nitronoid/tfl-status | (generated endpoint) line status | Comma ids, detail flag |
| 3 | Planned status for a date range | daanrongen/tfl-mcp | (generated endpoint) line status-by-date-range | Planned works lookup |
| 4 | Line disruptions by mode / by line | daanrongen/tfl-mcp, MMM-TFL | (generated endpoint) line disruption-by-mode | Agent JSON |
| 5 | Arrivals at a stop point | jamesalexatkin/tfl-cli, tfl-ts | (generated endpoint) stop-point arrivals | --select narrowing |
| 6 | Arrivals for line at stop | daanrongen/tfl-mcp | (generated endpoint) line arrivals | |
| 7 | Stop point search by name | daanrongen/tfl-mcp, tfl-ts | (generated endpoint) stop-point search | Offline FTS via sync |
| 8 | Stop points near lat/lon | daanrongen/tfl-mcp | (generated endpoint) stop-point get-by-geo-point | |
| 9 | Stop point detail | tfl-ts | (generated endpoint) stop-point get | |
| 10 | Line route sequence and stops on a line | daanrongen/tfl-mcp | (generated endpoint) line stop-points / route-sequence | |
| 11 | Timetable from a stop | tfl-ts | (generated endpoint) line timetable | |
| 12 | Journey planner A to B | anoopt/london-tfl-journey-status-mcp, mcp-tfl-journey | (generated endpoint) journey journey-results | |
| 13 | Bike point list/search/detail | daanrongen/tfl-mcp, apify urban-mobility-mcp | (generated endpoint) bike-point | Offline store |
| 14 | Road corridor status and disruptions | daanrongen/tfl-mcp | (generated endpoint) road | |
| 15 | Meta: modes, severity codes, disruption categories | tfl-ts | (generated endpoint) line meta-* / journey meta | |
| 16 | Line search by name | tfl-ts | (generated endpoint) line search | |
| 17 | Car park and charge connector occupancy | daanrongen/tfl-mcp | (generated endpoint) occupancy | |
| 18 | Air quality forecast | tfl-ts | (generated endpoint) air-quality | |
| 19 | Vehicle arrivals by vehicle id | tfl-ts | (generated endpoint) vehicle | |
| 20 | Mode-wide arrivals | tfl-ts | (generated endpoint) mode arrivals | |
| 21 | Offline search across lines, stop points, bike points | none (new) | tfl-pp-cli search | FTS5 over synced store |
| 22 | Sync reference data locally | none | tfl-pp-cli sync | SQLite store |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Next departures by name (10/10) | next | hand-code | Resolves a stop name via synced stop points (StopPoint/Search fallback), expands hubs, returns compact arrivals sorted by minutes | Use this command for upcoming arrivals at a stop you know by name. Do NOT use it to list arrivals for a whole line across all stops; use 'line arrivals' instead. |
| 2 | Cross-mode disruption sweep (10/10) | disrupted | hand-code | Joins rail-mode status and road status, drops Good Service, ranks by TfL severity | Use this command for a one-shot picture of everything currently disrupted across rail modes and roads. Do NOT use it to see what changed since your last check; use 'changed' instead. |
| 3 | Bike or dock finder (9/10) | bikes near | hand-code | Flattens BikePoint additionalProperties into bikes/e-bikes/empty docks, filters by thresholds, sorts by distance | Use this command to find the nearest dock with bikes, e-bikes or free spaces. Do NOT use it for a bike point's full metadata; use 'bike-point get' instead. |
| 4 | Journey with live status overlay (8/10) | commute | hand-code | Joins journey legs with one Line/{ids}/Status call and flags options touching a disrupted line | Use this command to plan A to B and see whether any leg is currently disrupted. Do NOT use it for raw journey planner output with every field; use 'journey results' instead. |
| 5 | Status change detector (7/10) | changed | hand-code | Diffs current line status against the last local snapshot and appends a new snapshot | Use this command when polling, to get only lines whose status changed since the previous run. Do NOT use it for the full current picture; use 'disrupted' instead. |
| 6 | Line reliability report (6/10) | reliability | hand-code | Aggregates local status snapshots per line: share not Good Service, worst severity, episodes | Use this command for historical disruption rates per line from locally stored snapshots. Do NOT use it for current status; use 'disrupted' instead. |

Stubs: none. Dropped: nothing required paid plans or keys; all endpoints are GET.
Base URL override: spec server api.digital.tfl.gov.uk hangs; use https://api.tfl.gov.uk.
