# Polish pass: digitraffic-fi-pp-cli

Scorecard 92 -> 92, verify 100% -> 100%, tools-audit 0 pending, live check 7/7. Ship recommendation: ship.

Fixes applied:
- disruptions: trackwork titles now end with the contractor named in the notice (internal/cli/disruptions.go).
- port/vessel: the "Ei tiedossa" ("not known") placeholder berth is omitted (internal/cli/dt_helpers.go).
- gofmt across the tree.

Skipped:
- gosec: 49 findings, all in generator-emitted files; retro candidates.
- Port-call camelCase keys: kept for --select compatibility.
- road camera distance_km 0: correct, cameras sit on the road.
- Date-only trackwork start: the API gives only a date.
- Missing examples on two spec-derived commands: generator-owned.
- Scorecard Cache Freshness / Data Pipeline / Error Handling: generator-shaped.

Process note: one early polish `go build` ran before the lane GOCACHE was exported and used the default cache. All file edits stayed inside the CLI directory.
