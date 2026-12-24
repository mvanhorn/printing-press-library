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
