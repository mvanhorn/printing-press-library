# Polish: cheapshark-pp-cli (Phase 5.5)

Ship recommendation: ship. Scorecard 89 -> 89, verify 100% -> 100%, tools-audit 0 -> 0 pending, gosec (hand-authored) 4 -> 0.

Fix applied: internal/cli/watch.go resolved 4 gosec G104 unhandled Close() findings by extracting scanWatchlistRows with a deferred rows.Close(); error-path db.Close() made explicit best-effort.

Skipped on purpose:
- Dead helpers endpointPositionalArgs/retainCLIQueryParams live in generated helpers.go (generator retro).
- verify compare/price/verdict 2/3: mock server search hits never match a real title; all three pass live.
- gosec findings in generator-emitted files (generator retro).
- verdict vs price all-time-low date: both upstream values; reconciling needs an extra live call per verdict.
- deals list numeric storeID and unrounded savings: generated endpoint mirror.
- MCP Tool Design 7/10, Cache Freshness 5/10: structural for a small keyless read-only API.

publish_validate: skipped (mid-pipeline). Full live dogfood re-run after the polish change (see dogfood results).
