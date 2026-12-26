# YNAB shipcheck (reprint)

Command: shipcheck --no-live-check (live sampling happens in the read-only live dogfood phase).
Result: 7 of 7 legs PASS (verify, validate-narrative, dogfood, workflow-verify, apify-audit, verify-skill, scorecard).
Scorecard: 87/100, grade A. Weak spots: MCP Desc Quality 5, MCP Tool Design 5, Cache Freshness 3, Vision 6, Data Pipeline Integrity 7 (no sync).
Dogfood novel features: 6 planned, 6 found.
Fixes applied this phase: none needed.
Known gap: no sync/local store (generator cannot sync wrapped list responses); the --max-age flag is still emitted.
Recommendation: ship, pending live dogfood on final code.
