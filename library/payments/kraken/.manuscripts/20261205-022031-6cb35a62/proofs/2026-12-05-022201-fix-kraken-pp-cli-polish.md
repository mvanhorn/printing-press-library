# Polish pass: kraken-pp-cli

Scorecard 80 -> 85, verify 100% -> 100%, dogfood WARN -> PASS, tools-audit 1 -> 0, gosec (hand-authored) 7 -> 0.
Live dogfood re-run after polish: 141/141 pass.

Fixes applied:
- candles.go: handle 7 unchecked Close() errors (gosec G104)
- helpers.go: remove 7 unused generated helpers (dogfood dead functions); patch drop-dead-endpoint-helpers
- mcp-descriptions.json: richer public_get-server-time description, applied via mcp-sync
- drop-resourceless-tail patch record: files list now root.go with a pp:patch marker
- tape: coverage_pct in report and stderr warning

Skipped: 48 gosec findings in generator-emitted files; 5 more unused generated helpers; tape --max-pages default kept at 5 (rate limit); scorecard path_validity/auth_protocol unverified for keyless API.

ship_recommendation: ship
