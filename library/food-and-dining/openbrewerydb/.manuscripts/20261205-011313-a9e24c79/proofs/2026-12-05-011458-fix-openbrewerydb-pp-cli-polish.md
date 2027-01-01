# Polish: openbrewerydb-pp-cli

Scorecard 95 -> 98, verify 100% -> 100%, dogfood WARN -> PASS, gosec (hand-authored) 2 -> 0, tools-audit 0 pending.
Live dogfood re-run 122/122 after polish edits.

Fixes applied:
- Removed dead generator helpers requiredInputWaived and hasChangedLocalFlags (no callers)
- Narrow #nosec G404 on math/rand in pick.go (random brewery picking, not security-sensitive)
- near JSON reports within_radius, truncated and a note when results hit --limit
- hotspots and gaps JSON carry unsynced:true plus a partial-data note when no sync is recorded

Skipped: 50 gosec findings all in generator-emitted files (retro); Error Handling 8/10 generator-owned.
ship_recommendation: ship
