# Polish (Phase 19) tfl-pp-cli

Scorecard 92 -> 92, verify 99% -> 99%, tools-audit 0 pending, dogfood PASS, gosec 0, govet 0.
Fixes: gofmt internal/cli/which.go.
Skipped (generator/scorer/tooling): mode verify 1/3 (generated promoted_mode.go), mock execute-pass limits on 4 commands,
MCP Quality counts 84 tools auth-required although auth is optional, output-review live-check classifies read-only novel commands as mutating.
ship_recommendation: ship. further_polish_recommended: no.
Post-polish live-dogfood fixes (agent decision under overnight batch authorization (2026-12-05), lane policy rev 2):
corrected examples/happy-args for line timetable, place get-by-geo, stop-point direction-to; Examples on refused aliases;
pp:no-error-path-probe on vehicle arrivals (TfL returns 200 [] for unknown vehicle ids);
dropped `occupancy list` (/Occupancy/CarPark returns HTTP 500 upstream consistently).
