# Polish (phase 19) binance-pp-cli

scorecard 95 -> 95, verify 100 -> 100, govet 0, tools-audit 0 pending, ship_recommendation: ship.

Fixes applied:
- pulse: liquidity_is_lower_bound is always emitted (dropped omitempty); regression test added
- pulse/rules: symbolsErr names the bad symbol(s) when Binance rejects a multi-symbol batch with -1121, exit 3
- gofmt -w . (whitespace in which.go)

Skipped (generator retro): 49 gosec findings in generated files only; dead endpointPositionalArgs helper in generated helpers.go; Cache Freshness 5/10 and Error Handling 8/10 from generated code.
