# Polish (Phase 5.5)
ship_recommendation: ship. scorecard 94->94, verify 100->100, dogfood PASS, live matrix 6/6, tools-audit 0 pending.
Fixes: dead #description doc links replaced with plain text (help, MCP descriptions, tools-manifest, README, SKILL, spec.json); 4 MCP resource descriptions cut mid-URL rewritten; which index bot/storm entries rewritten; gofmt which.go.
Skipped: 48 gosec findings in generator-emitted files; mcp_remote_transport/tool_design/cache_freshness need spec+regen; error_handling 409 idempotency n/a for read-only.
