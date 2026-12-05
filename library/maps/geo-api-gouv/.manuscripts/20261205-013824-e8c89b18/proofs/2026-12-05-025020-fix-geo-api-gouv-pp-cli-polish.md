# Polish (Phase 19) geo-api-gouv-pp-cli

Scorecard 95 -> 98, verify 100% -> 100%, dogfood FAIL(dead-code WARN) -> PASS, tools-audit 0 pending, go vet 0.

fixes_applied:
- Removed dead helpers requiredInputWaived and hasChangedLocalFlags from internal/cli/helpers.go (Dead Code 3/5 -> 5/5)
- audit-codes summary now includes an unverified counter so totals match the input when no local mirror exists

skipped_findings:
- gosec: 50 raw findings, all in generator-emitted files (G304, G115, G201, G703, G101, G302, G104, G202, G117, G119); generator retro candidates
- rank/near empty array before sync: array contract kept, stderr sync hint stays
- MCP Tool Design 7/10: needs mcp.intents in spec plus regenerate
- Error Handling 8/10: no concrete defect

publish_validate: skipped (mid-pipeline)
ship_recommendation: ship
