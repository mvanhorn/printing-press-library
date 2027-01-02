Manifest transcendence rows: 5 planned, 5 built. Phase 3 will not pass until all 5 ship.

# citybikes-pp-cli build log

## Priority 0 (foundation)
- Spec resources: networks list (syncable, response_path networks) and networks get (response_path network).
- Local store: generated networks table; added station_snapshots table in internal/store/extras.go (PK network_id, station_id, observed_at).

## Priority 1 (absorbed)
- networks list / networks get: generated endpoint commands with --fields passthrough.
- stations <network_id>: hand-written (internal/cli/stations.go), wired in root.go. Flat rows, --name, --min-bikes, --min-docks, --sort bikes|docks|name, --limit. Records snapshots.
- sync --resources networks + search --type networks: framework.

## Priority 2 (transcendence)
- nearest: haversine ranking, auto network by centroid (local catalog first), --dock, --min, --radius, --ebike, --vehicles, --network; reports nearby_networks within 25 km.
- networks find: --city, --country, --company, --name, --near-lat/--near-lng, --gbfs, --ebikes, --limit; auto data source.
- summary: bikes, docks, e-bikes, empty/full stations, bikes_docked_pct, stale stations (--stale-after).
- trip: pickup with >= --min-bikes near origin, dropoff with >= --min-docks near destination, straight-line ride distance.
- history: local snapshots, newest first or --by-hour medians.

## Shared core
- internal/cli/citybikes_core.go: types, tolerant company parsing (string or list), haversine, catalog loader (local store first unless --data-source live), fetchNetworkDetail + snapshot recording, timestamp normalization ("+00:00Z" suffix).
- Unit tests: internal/cli/citybikes_core_test.go.

## Live smoke (2026-12-05)
- networks find --country ES: 77 of 815; stations bicing: 548 stations; nearest Barcelona: 62 m station; trip Barcelona: pickup 62 m, dropoff 131 m, ride 2066 m; summary bicing: 5214 bikes, 37.6% docked; history --by-hour after one fetch: 548 samples hour 10; unknown network -> 404 exit 3.
- Found: centroid auto-pick near Times Square chose joco-new-york over citi-bike-nyc. Fixed by reporting nearby_networks and using --network in NYC examples.
