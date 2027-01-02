# Polish pass (printing-press-polish, mid-pipeline)
Scorecard 80 -> 84. Verify 100% -> 100%. Dogfood WARN -> PASS. gosec (hand-written) 1 -> 0. Tools-audit 0 pending.
Fixes: inlined novel-command annotation maps (helper hid mcp:read-only from verify/scorecard); gate emits {} / [] instead of null; removed 7 dead helpers from helpers.go; narrow #nosec G304 on the user-named lockfile read; gofmt which.go.
Skipped: 48 gosec findings in generator-owned files; mock verify cannot serve OSV shapes (live verify 100%).
ship_recommendation: ship
After polish: live dogfood re-minted, 110/110 PASS.
