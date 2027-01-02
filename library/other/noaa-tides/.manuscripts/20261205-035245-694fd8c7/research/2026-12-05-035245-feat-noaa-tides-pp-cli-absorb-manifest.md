# noaa-tides-pp-cli Absorb Manifest

Sources: GClunies/noaa_coops (Python), RyanCardin15/NOAA-Tides-And-Currents-MCP (TypeScript MCP), coops-mcp (PyPI), mcnoaa-tides (PyPI), tamnd/noaa-tides-cli (Go).

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Tide predictions (hilo/interval) | noaa_coops Station.get_data(product=predictions); RyanCardin15 MCP get_tide_predictions | (generated endpoint) data predictions | --json/--csv, typed flags, range chunking |
| 2 | Observed 6-min water levels | noaa_coops; coops-mcp | (generated endpoint) data water-level | Auto-chunk past 31-day limit |
| 3 | Hourly heights / high_low / daily_mean / monthly_mean / one-minute | noaa_coops | (generated endpoint) data hourly-height, high-low, daily-mean, monthly-mean, one-minute-water-level | per-product limits enforced |
| 4 | Met data: air/water temp, wind, pressure, humidity, visibility, conductivity, salinity, air gap | noaa_coops; RyanCardin15 MCP get_meteorological_data | (generated endpoint) data air-temperature ... air-gap | One command per product |
| 5 | Currents observations and predictions | RyanCardin15 MCP get_currents / get_current_predictions | (generated endpoint) data currents, data currents-predictions | bin + interval max_slack |
| 6 | Station list by type | RyanCardin15 MCP get_stations; noaa_coops | (generated endpoint) stations list | synced to SQLite |
| 7 | Station details/datums/harmonics/sensors/flood levels/products/benchmarks/nearby | noaa_coops Station metadata; MCP get_station_details/get_datums | (generated endpoint) stations get, datums, harcon, sensors, floodlevels, details, products, benchmarks, nearby | --select narrowing |
| 8 | Station search by name/state | MCP search tools | noaa-tides-pp-cli stations find | offline over synced store |
| 9 | Nearest stations to lat/lon | mcnoaa-tides find_nearest | noaa-tides-pp-cli stations near | haversine over local store, float lat/lon |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Tide threshold windows | tides window | hand-code | Interpolates 6-minute predictions into contiguous below/above-threshold windows; competitors return raw rows | Use this command to find time intervals when predicted water is below/above a height. Do NOT use it for the next high/low at a place; use 'tides near' instead. |
| 2 | Slack-water windows | currents slack | hand-code | Turns 6-minute current predictions into slack windows with following flood/ebb | none |
| 3 | Surge residual | surge | hand-code | Joins chunked observed and predicted series on timestamp | Use this command for an observed-minus-predicted series over a date range. Do NOT use it for a one-shot "right now" snapshot; use 'conditions' instead. |
| 4 | Conditions snapshot | conditions | hand-code | Fans out latest readings across products into one object with residual | Use this command for the latest readings at one station now. Do NOT use it for residuals over a time range; use 'surge' instead. |
| 5 | Flood outlook | flood outlook | hand-code | Joins mdapi flood thresholds with hilo predictions | Use this command to check upcoming highs against flood thresholds. Do NOT use it for generic below/above windows; use 'tides window' instead. |
| 6 | Nearest-place tide answer | tides near | hand-code | Local station store haversine plus live hilo predictions | Use this command for upcoming highs/lows near a coordinate. Do NOT use it just to list stations; use 'stations near' instead. |

No stubs. Scope limits: read-only only, keyless only.

Gate decision: Approve, generate now. Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
