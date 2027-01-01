# Phase 5.5 polish: lemmy-pp-cli

Scorecard 96 -> 96, verify 100% -> 100%, dogfood PASS -> PASS, tools-audit 0 pending, go vet 0.
Fixes: thread --agent keeps deleted/removed flags; posts crossposts searches both trailing-slash URL forms (Lemmy URL search is exact match) with TestCrosspostQueryForms; community handles reworded in research notes; 6 pii-audit email-shape hits (community handles in name-at-instance form) accepted with reason; gofmt.
Skipped: 49 gosec findings, all in generator-emitted files (retro); MCP Tool Design 7/10 needs spec mcp.intents + regen; Cache Freshness 5/10 generator-owned; live-check one rotating 10s timeout per run (upstream latency; commands run 0.2-2.8s by hand).
ship_recommendation: ship
