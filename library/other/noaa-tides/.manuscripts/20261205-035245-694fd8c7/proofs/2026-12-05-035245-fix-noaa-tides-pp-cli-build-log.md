Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# noaa-tides-pp-cli build log

## Built
- Generated: `data <product>` for all 18 datagetter products, `stations list|get|details|datums|harcon|sensors|floodlevels|products|benchmarks|nearby|tidepredoffsets|bins` from the Metadata API. Every datagetter call sends `application=noaa-tides-pp-cli`.
- Client (internal/client/noaa_datagetter.go): datagetter begin/end ranges longer than NOAA's documented per-product limit (1-minute 4 days, 6-minute/currents 31 days, hourly/high_low 1 year, daily_mean 10 years, monthly_mean 200 years, hilo predictions 10 years, max_slack 1 year) are split into sequential requests and the row arrays merged. NOAA's HTTP-200 and HTTP-400 `{"error":{"message"}}` envelopes are mapped to typed errors (invalid station / no data -> exit 3, other -> exit 5). Datagetter responses bypass the response cache (live data).
- Absorbed hand-built: `stations near` (haversine over the per-type station catalog), `stations find` (name/ID substring + state). The catalog is stored per station type in `noaa_station_catalog` with a completeness row (`noaa_station_catalog_state`) keyed by type; local reads happen only when a full fetch of that type is recorded and less than 7 days old.
- Novel: `tides near`, `tides window`, `currents slack`, `surge`, `conditions`, `flood outlook`.
- Removed 4 unreferenced generated helpers in helpers.go (dogfood dead-function findings).
- Unit tests: windows, slack, surge join, flood classification, nearest, station id validation, chunking, merge, error envelope.

## Deferred
- None of the approved rows. No body fields (read-only GET surface).

## Generator limitations found
- Hand-written datagetter range limits live in the client because the spec format has no per-endpoint range-limit hint.
