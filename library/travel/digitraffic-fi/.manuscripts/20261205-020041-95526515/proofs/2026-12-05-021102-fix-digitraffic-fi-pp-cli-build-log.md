Manifest transcendence rows: 7 planned, 7 built. Phase 3 will not pass until all 7 ship.

# digitraffic-fi-pp-cli build log

## Built
- Generated surface: 61 typed endpoints across rail (rata), road (tie), marine (meri) from three trimmed official OpenAPI specs, merged with absolute per-host URLs. Operation IDs and x-pp-resource renamed for clean commands (live-trains station/route, trains get/latest/by-date, compositions, train-locations, metadata *, weather *, weathercams *, traffic *, tms *, signs, ais *, port-calls *, winter-navigation *, aton faults, rail-restrictions, trackwork, passenger-information active).
- Required `Digitraffic-User: digitraffic-fi-pp-cli` header declared as a required header param so the client sends it on every request; gzip handled by Go transport.
- Novel (hand-code, internal/cli): board, train, road-weather near, road, vessel, port, disruptions; shared helpers in dt_helpers.go with table tests in dt_helpers_test.go.

## Intentionally deferred / excluded
- DATEX2 XML, CSV, ZIP (GTFS/NeTEx), SIRI, GeoJSON duplicates, history dumps, version-polling feeds, deprecated v1 road/marine endpoints, maintenance tracking, counting sites.

## Generator limitations found
- Multi-spec merge keeps each operation's absolute host but adds a per-command `--digitraffic-user` flag for the required header (harmless, noisy).
- Novel-host gate needed `discovery/documented-urls.txt` for the weathercam image host that is only referenced in API prose.
