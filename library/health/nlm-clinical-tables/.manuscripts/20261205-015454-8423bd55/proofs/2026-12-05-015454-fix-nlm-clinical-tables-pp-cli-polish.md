# Polish result (phase 19)

Scorecard 95 -> 95, verify 100% -> 100%, tools-audit 0 pending, gosec (hand-written) 1 -> 0, go vet 0.

Fixes applied:
- resolve: --file path goes through filepath.Clean (G304 in hand-authored resolve.go)
- find: stable phrase-first ordering within each table so whole-phrase matches rank above token-only matches; Long help updated; unit test added
- gofmt on internal/cli/which.go after dogfood resync

Skipped (structural or generator-owned):
- dogfood WARN defaultSyncResources empty; Cache Freshness 5/10 (search-only API, novel commands are live)
- MCP Tool Design 5/10, Token Efficiency 7/10 (needs spec intents + regenerate)
- 49 gosec findings in generator-emitted files (retro)
- dogfood which.go resync emits unformatted Go (retro)

ship_recommendation: ship
