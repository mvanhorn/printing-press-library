# Phase 4.8 / 4.9 review findings (coinbase-exchange-pp-cli)

Reviewer: general-purpose subagent, read-only. Result: 0 errors, 9 warnings.

Fixed:
1. movers rationale said three calls; now "two calls" (research.json and fan-out surfaces).
2. quote "in one call" -> "in one command" (it makes one stats call plus one ticker per pair).
3. movers "every trading pair" -> "every active trading pair" (disabled/delisted dropped unless --include-disabled).
4. Recipe "Daily history then risk stats" retitled "Load daily history for compare".
5. Trigger phrase "top crypto movers today" -> "top movers on coinbase today".
8. README `<binary>` placeholder in the Gatekeeper command replaced with the binary name.

Accepted (explained):
6. SKILL lists three --deliver sinks; binary also accepts spacefast:<name>. Generator template text, not CLI-specific.
7. README/AGENTS credential wording on a keyless CLI. Generator template boilerplate; no false command claims.
9. Category "payments" is the orchestrator-assigned library category for this lane.
