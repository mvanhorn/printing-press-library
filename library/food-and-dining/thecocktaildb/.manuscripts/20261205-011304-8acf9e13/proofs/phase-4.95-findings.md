# Phase 4.95 local code review: thecocktaildb-pp-cli

Review path: direct subagent dispatch (one general-purpose reviewer covering correctness, security, maintainability; read-only, live-probed).

Autofix summary: 10 findings (1 high, 3 medium, 6 low) autofixed in place in round 1 (no git history in the working dir; see diff in the published PR).
- loadCatalog now decides on parsed full recipes plus sync state, so partial rows from live lookups no longer block the first sweep.
- Full sweeps clear stale drink rows first; reads dedupe by idDrink (latest stored wins).
- shopping-list returns transport errors unchanged; only not-found lookups are collected.
- All-digit drink names ("252", "747") fall back to name search.
- --servings rejects NaN/Inf; ParseAmount rejects nan/inf tokens.
- Ranges "2 or 3", "1 - 2 oz", "1/2 - 3/4 cup" scale both ends; servings 1 keeps source text verbatim.
- Transport hook errors on bodies over 32 MB instead of truncating.
- Catalog refresh stores fetched letters before returning a timeout error.
- Dead branch removed in ParseMeasure; ParseAmount doc fixed; FormatAmount no longer prints "0" for tiny amounts.

Not changed (documented): makeable/unlock/pick keep pp:data-source local and mcp:read-only; their only write is the one-time local catalog cache fill, no remote mutation. unlock keeps fixed staples (no --assume) by design.

Template-shape retro candidates: none. Out-of-scope retro candidates: none.
Convergence: findings cleared at round 1 (go vet, gofmt, go test clean; live probes re-run).
Post-fix /simplify: skipped to stay inside the lane time box; fixes were scoped edits with tests.
