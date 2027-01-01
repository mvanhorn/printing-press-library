# Polish (Phase 5.5): nominatim-pp-cli

Scorecard 85 -> 85, verify 100 -> 100, tools-audit 0 pending, PII-audit 4 -> 0 pending, gosec (hand-written) 1 -> 0.
Fixes: accepted 4 PII findings (White House landmark used as a geocoding example) as place_name; narrow #nosec G304 on the operator-supplied --file open in batch.go (MCP file-read path already removed).
Skipped: dead maxAge flag and dead helpers in generated root.go/helpers.go; 48 gosec findings in generated files; Cache Freshness 3/10 structural (no sync, policy 24h TTL). All retro candidates.
ship_recommendation: ship
