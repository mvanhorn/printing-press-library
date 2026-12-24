# Polish: aviationweather-pp-cli

scorecard 90 -> 93, verify 100 -> 100, dogfood WARN -> PASS, go vet 0, tools-audit 0.
Fixes: removed 7 dead helpers in helpers.go; trend reports "variable" / "recovering" directions; brief strips leaked WMO bulletin headers from PIREP raw text; gofmt which.go.
Skipped: gosec findings all in generator-emitted files (retro); verify mock cannot exercise multi-endpoint novel commands (all pass live); brief latency is API-bound.
ship_recommendation: ship
