# Polish (Phase 19) devto-pp-cli
scorecard 96 -> 96; verify 98% -> 100%; dogfood PASS -> PASS; tools-audit 0; go vet clean; ship_recommendation: ship.
Fixes: removed dead `organizations` list resource from default sync, export, resource paths, workflow archive list and bundled spec.json (dev.to 404s GET /api/organizations); declared pp:typed-exit-codes "0,2" on tag-pulse (malformed-tag usage error); gofmt which.go.
Skipped: gosec raw findings all in generator-emitted files; cache freshness 5/10 and MCP token efficiency 7/10 structural.
Research spec /api/organizations was already removed in Phase 18 (verified).
Live dogfood and shipcheck re-run after polish (see acceptance marker).
