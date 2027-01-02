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
