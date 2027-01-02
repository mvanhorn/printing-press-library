# OSRM CLI Absorb Manifest

Sources: py-osrm-client (tomrss), routingpy (gis-ops), osrm-py, ni-c/osm-mcp, GRABOSM/osm-mcp, NERVsystems/osmmcp, OSRM v5.24 HTTP docs.

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Route between 2+ coordinates (alternatives, steps, annotations, geometries, overview, continue_straight, waypoints) | py-osrm-client route / routingpy OSRM.directions / osm-mcp route | (generated endpoint) route get | All documented options as flags, --json/--select, 1 req/s limiter |
| 2 | Distance/duration matrix (sources, destinations, annotations, fallback_speed, fallback_coordinate, scale_factor) | routingpy OSRM.matrix / py-osrm-client table | (generated endpoint) table get | Agent-native output, configurable server |
| 3 | Snap to nearest road (number) | py-osrm-client nearest | (generated endpoint) nearest get | --number candidates, compact output |
| 4 | Map matching of GPS trace (timestamps, radiuses, gaps, tidy, waypoints) | py-osrm-client match | (generated endpoint) match get | Full option coverage |
| 5 | Trip / TSP round trip (roundtrip, source, destination) | py-osrm-client trip | (generated endpoint) trip get | Full option coverage |
| 6 | General options (bearings, radiuses, hints, approaches, exclude, snapping, skip_waypoints, generate_hints) | OSRM docs | (behavior in osrm-pp-cli route) flags on every service command | Same flags across services |
| 7 | Configurable host/base URL | routingpy base_url, py-osrm-client base_url | (behavior in osrm-pp-cli doctor) OSRM_BASE_URL env / config base_url | Point at self-hosted OSRM |
| 8 | Rate limiting / polite demo-server use | osm-mcp rate limiting | (behavior in osrm-pp-cli route) client-side 1 req/s + osrm-pp-cli User-Agent | Policy-compliant by default |

Dropped: tile service (binary Mapbox vector tiles, not useful in a terminal).

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Closest-of-N ranking (8/10) | closest | hand-code | One table call with sources=0, labeled sorted ranking with --within threshold and --limit; no client offers it | Use this command to rank many candidate destinations from ONE origin. Do NOT use it to split many jobs across several depots; use 'assign' instead. Do NOT use it to find which stop adds the least time to an A-to-B drive; use 'detour' instead. |
| 2 | Readable directions (8/10) | directions | hand-code | One route call with steps=true rendered as numbered instructions from OSRM maneuver type/modifier/name | none |
| 3 | Nearest-depot assignment (8/10) | assign | hand-code | One table call sources=depots destinations=jobs; per-job argmin with labeled output and per-depot counts | Use this command to give each job its nearest depot or driver from several origins. Do NOT use it to rank candidates from a single origin; use 'closest' instead. |
| 4 | Ordered stop plan (7/10) | tour | hand-code | One trip call mapped back to input labels with per-leg and cumulative distance/duration | Use this command to choose the visiting order for an unordered set of stops. Do NOT use it for turn-by-turn instructions on a fixed order; use 'directions' instead. |
| 5 | Detour cost (6/10) | detour | hand-code | One table call over from+stops+to; added time per stop = from->stop + stop->to - from->to, ranked | Use this command to find which candidate stop adds the least time to an A-to-B drive. Do NOT use it to rank candidates by distance from one point; use 'closest' instead. |

### Gate decision
Accepted the recommended shipping scope (8 absorbed + 5 novel, all read-only, no stubs, nothing needing keys or paid plans). Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
