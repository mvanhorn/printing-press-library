# Polish result: themealdb-pp-cli (phase 19)

scorecard 91 -> 94, verify 100 -> 100, dogfood WARN -> PASS, gosec hand-written 7 -> 0, tools-audit 0 pending.

Fixes applied:
- rows.Close/rows.Err handled in meal_model.go and quality.go
- 7 dead helpers removed from internal/cli/helpers.go
- shopping-list totals use one format ("200 g"), "unspecified" when no measure
- pick empty-result note gives local meal count and points to sync
- gofmt (which.go)

Skipped: stale 25-meal test db (fresh sync loads 790), Dominica area is valid, pantry coverage semantics correct, generic search structure, 50 gosec findings in generated files.

ship_recommendation: ship
