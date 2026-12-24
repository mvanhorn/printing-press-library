### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Route between 2+ coordinates (alternatives, steps, annotations, geometries, overview, continue_straight, waypoints) | py-osrm-client route / routingpy OSRM.directions / osm-mcp route | (generated endpoint) route get | All documented options as flags, --json/--select, 1 req/s limiter |
| 2 | Distance/duration matrix (sources, destinations, annotations, fallback_speed, fallback_coordinate, scale_factor) | routingpy OSRM.matrix / py-osrm-client table | (generated endpoint) table get | Agent-native output, configurable server |
| 3 | Snap to nearest road (number) | py-osrm-client nearest | (generated endpoint) nearest get | --number candidates, compact output |
| 4 | Map matching of GPS trace (timestamps, radiuses, gaps, tidy, waypoints) | py-osrm-client match | (generated endpoint) match get | Full option coverage |
| 5 | Trip / TSP round trip (roundtrip, source, destination) | py-osrm-client trip | (generated endpoint) trip get | Full option coverage |
| 6 | General options (bearings, radiuses, hints, approaches, exclude, snapping, skip_waypoints, generate_hints) | OSRM docs | (behavior in osrm-pp-cli route get) flags on every service command | Same flags across services |
| 7 | Configurable host/base URL | routingpy base_url, py-osrm-client base_url | (behavior in osrm-pp-cli doctor) OSRM_BASE_URL env / config base_url | Point at self-hosted OSRM |
| 8 | Rate limiting / polite demo-server use | osm-mcp rate limiting | (behavior in osrm-pp-cli route get) client-side 1 req/s + osrm-pp-cli User-Agent | Policy-compliant by default |
