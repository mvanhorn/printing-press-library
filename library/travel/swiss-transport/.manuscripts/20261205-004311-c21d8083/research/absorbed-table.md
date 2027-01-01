### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Station search by name | official /mcp find_stations; spt_cli; fahrplan | (generated endpoint) locations list | JSON/--select, type filter (station/poi/address) |
| 2 | Nearby stops by coordinate | official /mcp stations_nearby | (generated endpoint) locations list | --x/--y with distance in meters |
| 3 | Connections A to B (via, date, time, arrive-by, modes, limit, page) | official /mcp connections; fahrplan; spt_cli; sbb-tui | (generated endpoint) connections list | every documented param incl. walkingSpeed, minTransferTime, sharedMobility, geometry |
| 4 | Departure/arrival board | official /mcp departures; python-opendata-transport; sbb-tui | (generated endpoint) stationboard get | showCancelled, modes, datetime, arrival boards |
| 5 | Field limiting (fields[]) | transport.opendata.ch fields[] | (behavior in swiss-transport-pp-cli connections list) --fields passthrough plus global --select | smaller agent payloads |
| 6 | Full trip with all stops and delays | transport.opendata.ch /trip (no wrapper covers it) | (generated endpoint) trip get | by trip id or train number |
| 7 | Train formation (coach order, sectors) | transport.opendata.ch /formation (no wrapper covers it) | (generated endpoint) formation get | status handling (pending/available/none) |
| 8 | Fare for a connection | transport.opendata.ch POST /fare (no wrapper covers it) | (generated endpoint) fare create | read-only price lookup, --stdin body |
| 9 | Health check | /v1/health | swiss-transport-pp-cli doctor | generated doctor |
