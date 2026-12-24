Polish pass (printing-press-polish, mid-pipeline):
  Verify:      100% -> 100%
  Scorecard:   91 -> 92
  Tools-audit: 1 -> 0 pending findings
  gosec (hand-written): 1 -> 0
  Fixed:
  - pcio_helpers.go openInput: filepath.Clean plus a narrow #nosec G304 (reading the user-named input file is the command's purpose)
  - mcp-descriptions.json overrides for random_place, random_postcode, places_search, then mcp-sync; MCP description quality 7 -> 10
  - locate: --limit also caps alternatives (max 5); flag help updated
  - locate: distance_m rounded to 1 decimal
  - gofmt on generator-synced internal/cli/which.go
  Skipped (generator-owned or structural):
  - dead retainCLIQueryParams in generated helpers.go
  - defaultSyncResources empty: lookup-only API, all novel commands are live
  - 48 gosec findings in generated files
  - dogfood re-syncs which.go without gofmt alignment
  ship_recommendation: ship
