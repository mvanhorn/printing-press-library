# Polish (Phase 5.5) rijksmuseum-pp-cli

ship_recommendation: ship

| Gate | Before | After |
|---|---|---|
| Scorecard | 88/100 | 88/100 |
| Verify | 100% (30/30) | 100% (30/30) |
| Tools-audit pending | 0 | 0 |
| gosec (hand-authored) | 10 | 0 |
| go vet | 0 | 0 |

Fixes: openBrowser re-checks IIIF host; temp-file cleanup errors discarded explicitly; image dirs 0o750; object image no longer mcp:read-only (--open/--out stripped from MCP tool); wallpapers --out stripped from MCP tool; maker/object group descriptions rewritten; gofmt.

Skipped: 48 gosec findings in generator-emitted files (retro candidates); cache_freshness 3/10 structural (no sync, live API); mcp_quality 8/10 structural (2 endpoints).

Post-polish live dogfood rerun: PASS 113/113 (phase5-acceptance.json refreshed).
