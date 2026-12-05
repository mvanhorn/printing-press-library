# Polish: monarch-initiative-pp-cli
scorecard 96 -> 96, verify 98% -> 98%, live dogfood PASS -> PASS (166/166 after polish), gosec 1 -> 0, go vet 0.
Fixes: crosswalk.go --file filepath.Clean + narrow #nosec G304; dossier.go truncated covers --top cuts, adds shown/fetch_incomplete; differential.go help notes semsim ranking passthrough and points to explain-match.
Skipped: verify association 1/3 is a verifier leaf-name happy-args collision (entity summary association); mock-only exec 2/3 on live novel commands; 47 gosec findings in generator-emitted files; MCP Tool Design 7/10 and Cache Freshness 5/10 are structural.
ship_recommendation: ship
