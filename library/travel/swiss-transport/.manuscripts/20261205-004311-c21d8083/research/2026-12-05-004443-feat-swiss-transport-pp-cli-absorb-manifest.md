# Swiss Transport CLI Absorb Manifest

Accepted under overnight batch authorization (2026-12-05), lane policy rev 2: agent decision, read-only scope, no credential-gated features (none exist; API is keyless). POST /fare is a read-only price lookup, not a mutation.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Station search by name | official /mcp find_stations; spt_cli; fahrplan | (generated endpoint) locations | JSON/--select, type filter (station/poi/address) |
| 2 | Nearby stops by coordinate | official /mcp stations_nearby | (generated endpoint) locations | --x/--y with distance in meters |
| 3 | Connections A to B (via, date, time, arrive-by, modes, limit, page) | official /mcp connections; fahrplan; spt_cli; sbb-tui | (generated endpoint) connections | every documented param incl. walkingSpeed, minTransferTime, sharedMobility, geometry |
| 4 | Departure/arrival board | official /mcp departures; python-opendata-transport; sbb-tui | (generated endpoint) stationboard | showCancelled, modes, datetime, arrival boards |
| 5 | Field limiting (fields[]) | transport.opendata.ch fields[] | (behavior in swiss-transport-pp-cli connections) --fields passthrough plus global --select | smaller agent payloads |
| 6 | Full trip with all stops and delays | transport.opendata.ch /trip (no wrapper covers it) | (generated endpoint) trip | by trip id or train number |
| 7 | Train formation (coach order, sectors) | transport.opendata.ch /formation (no wrapper covers it) | (generated endpoint) formation | status handling (pending/available/none) |
| 8 | Fare for a connection | transport.opendata.ch POST /fare (no wrapper covers it) | (generated endpoint) fare | read-only price lookup, --stdin body |
| 9 | Health check | /v1/health | swiss-transport-pp-cli doctor | generated doctor |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|------------------|
| 1 | Plan and price | price | 10/10 | hand-code | /connections then POST /fare per connection; route plus CHF full and half-fare per class; "no price" on 503/400/404 | No wrapper exposes /fare; docs example needs curl+jq+curl | Use this command to get route plus ticket price in one step. Do NOT use this command to price a connection object you already have; use 'fare create' instead. |
| 2 | Next departures A to B | next | 9/10 | hand-code | /connections compact rows (dep/arr, platform, delay, transfers, products, capacity) with --sort time or crowd | Brief priority; no CLI gives agent JSON | Use this command for the next few departures between two stations right now. Do NOT use this command for the final connection of the day; use 'last' instead. |
| 3 | Transfer slack | transfers | 8/10 | hand-code | /connections sections: next departure minus previous arrival (prognosis-aware) per change, flag tight/missed | Thesis: connection + transfer slack uncovered | Use this command to judge whether the changes on a journey are safe. Do NOT use this command just to list departures; use 'next' instead. |
| 4 | Station delay summary | delays | 8/10 | hand-code | /stationboard showCancelled=1 aggregated: on-time/late/cancelled counts, median/max delay, worst journeys | Workflow 3 | Use this command for a summary of how late or disrupted a station is. Do NOT use this command for the raw departure list; use 'stationboard' instead. |
| 5 | Follow a train | follow | 8/10 | hand-code | /trip by id or number; passList vs clock gives last passed, next stop, delay, remaining stops | No CLI exposes /trip | Use this command to see where a specific train is now. Do NOT use this command for the static full stop list; use 'trip' instead. |
| 6 | Where to stand | coach | 7/10 | hand-code | /connections first train trip.id+date then /formation at boarding stop; sectors holding requested class/offer | No CLI exposes /formation | Use this command to find which platform sector to wait at for a coach type. Do NOT use this command for the raw coach order of a known trip; use 'formation' instead. |
| 7 | Last connection home | last | 7/10 | hand-code | /connections late-evening with page stepping to find last same-service-day departure | Persona-derived | Use this command for the final connection of the service day. Do NOT use this command for upcoming departures now; use 'next' instead. |

Stubs: none.
