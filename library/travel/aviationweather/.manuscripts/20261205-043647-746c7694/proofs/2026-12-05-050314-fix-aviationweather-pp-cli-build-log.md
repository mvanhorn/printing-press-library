Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# aviationweather-pp-cli build log

## Built
- Generated surface: 18 promoted endpoint commands (metar, taf, pirep, sigmet, gairmet, airmet, cwa, mis, tcf, windtemp, areafcst, fcstdisc, stationinfo, airport, navaid, fix, feature, obstacle) from the official AWC OpenAPI 3.1 spec with an overlay (base URL /api/data, json default format sent on the wire, deprecated airsigmet/isigmet/dataserver dropped, rate limit 1.5 req/s under AWC's 100/min, x-resource-id for sync).
- Novel (hand-code, live): brief, taf-window, crosswind, categories, alternates, trend. Shared helpers in internal/cli/awc_common.go; behavior tests in awc_common_test.go.
- Hand patches: internal/client/client.go maps AWC 204 No Content to an empty JSON list; internal/cli/root.go forces NoCache because AWC data is live.

## Deferred / dropped
- Deprecated endpoints airsigmet, isigmet, dataserver (superseded by sigmet/metar/taf).
- Non-JSON formats (raw, xml, iwxxm, decoded) on JSON endpoints: the generated client asserts JSON for endpoints whose spec declares application/json. rawOb/rawTAF fields carry the raw text.

## Generator limitations found
- Optional query params with a schema default are treated as server defaults and never sent; a spec whose CLI-preferred default differs from the server default (format=json vs server raw) needs required:true + default as a workaround.
- Paths under a shared prefix (/api/data/*) collapse into one `data list-<x>` resource unless the prefix moves into the server URL.
- OpenAPI 3.1 `properties: {x: null}` fails the kin-openapi loader ("value MUST be an object").
- Endpoint mirrors with a declared JSON response reject text/plain bodies even when the format param selects raw/xml.
- 204 No Content surfaces as "API returned an empty response body; expected JSON".
