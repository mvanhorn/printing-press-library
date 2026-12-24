# Polish (phase 19) ban-adresse-pp-cli
Scorecard 92 -> 92, verify 100 -> 100, gosec (hand-written) 4 -> 0, tools-audit 0 pending, live dogfood 119/119 PASS after edits.
fixes_applied:
- triage --out-dir created 0750 (gosec G301)
- narrow #nosec G304 with reasons on user-chosen paths (triage.go, batch.go, ban_shared.go readCSVFile)
skipped: generator-owned dead code and 50 gosec findings in generated files; sync no-op is structural (keyless query-only API).
ship_recommendation: ship
