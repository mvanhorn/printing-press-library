# Polish (Phase 5.5): xkcd-pp-cli

Polish ship recommendation: ship. Scorecard 88 -> 88, verify 100% -> 100%, tools-audit 0 pending, gosec hand-authored 19 -> 0 (48 remaining in generator-emitted files, retro candidates).

Fixes applied by polish:
- cite: explicit --format prints paste-ready text even when piped; --json/--agent still JSON.
- gosec G104: Close() errors explicitly discarded on read-only handles (xkcd_sync, xkcd_search, xkcd_random, refs, cite, mirror).
- gosec G404/G115/G301/G306: narrow #nosec with reasons (random pick, cleanText rune bound, public images into a user-chosen dir).

Skipped: generator-emitted gosec findings; cache_freshness/data_pipeline_integrity structural (hand-written polite crawler); mcp_tool_design needs a spec intents edit plus regenerate.

After polish: research.json Bot loop recipe and troubleshoot updated, docs re-synced via dogfood, live dogfood re-run 139/139 PASS (agent decision under overnight batch authorization (2026-12-05), lane policy rev 2).
