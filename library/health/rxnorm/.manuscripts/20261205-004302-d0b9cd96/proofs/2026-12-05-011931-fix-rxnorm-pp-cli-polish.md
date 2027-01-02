# Polish

ship_recommendation: ship
scorecard 91 -> 93; verify 98.3% -> 98.3%; tools-audit 8 -> 0 pending; gosec (hand-written) 2 -> 0.
Fixes: strconv.ParseFloat for approximate score; filepath.Clean + scoped nosec on --file open; mcp-descriptions.json for 9 thin tools; gofmt which.go.
Skipped: generator-owned gosec findings and dead retainCLIQueryParams (retro); resolve 'lipitor 20 mg' returns SBDC 617317 rather than SBD (ranking feature, non-blocking).
