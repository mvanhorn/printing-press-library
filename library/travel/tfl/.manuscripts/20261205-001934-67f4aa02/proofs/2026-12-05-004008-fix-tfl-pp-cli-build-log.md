Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# tfl-pp-cli build log

## Spec fixes before generate (derived spec)
- Server switched from https://api.digital.tfl.gov.uk (hangs) to https://api.tfl.gov.uk.
- Optional app_key query auth via TFL_APP_KEY (x-auth-optional); app_id scheme dropped.
- /Search* operations given x-pp-resource site_search (reserved "search" collision).
- Dotted ASP.NET wire names fixed: location.lat/lon -> lat/lon, placeGeo.* -> swLat etc, dateRangeNullable.* -> startDate/endDate; duplicates of path params (dateRange.*, postcodeInput.postcode, location.* on /Place/{type}/At) dropped. Live probe: `location.lat` returns 404, `lat` returns results.
- x-learn seeds for tube lines and modes.

## Built (Priority 2, hand-code)
- next: stop name -> StopPoint/Search -> hub expansion -> arrivals, sorted, --line/--direction/--limit. live.
- disrupted: Line/Mode/{modes}/Status (+ Road/all/Status with --roads), non-Good only, ranked by severity. live.
- bikes near: BikePoint flatten additionalProperties, haversine, --min-bikes/--ebike/--docks/--radius. live.
- commute: Journey/JourneyResults + Line/{ids}/Status overlay; hub ids resolved to child 940G station (journey planner returns 300 for HUB ids). live.
- changed: snapshot diff in tfl_status_snapshots (internal/store/tfl_migrations.go). live + local write.
- reliability: aggregates snapshots (share disrupted, worst, episodes). local; empty store returns exit 0 with note.
- Tests: internal/cli/tfl_shared_test.go (parsers, diff, aggregation, snapshot round trip).

## Priority 1 review gate
line status-by-mode tube, stop-point arrivals stop-point 940GZZLUOXC, bike-point get BikePoints_1, journey results: --help examples present, --dry-run exit 0, --json valid.

## Deferred / limitations
- Generated `sync` resource paths come from the spec's first list-ish GET per tag (e.g. line -> /Line/Meta/DisruptionCategories); novel commands do not depend on sync.
- Generator note: OpenAPI params with dotted names are passed through verbatim; the apis.guru TfL spec has several that the live API rejects.
