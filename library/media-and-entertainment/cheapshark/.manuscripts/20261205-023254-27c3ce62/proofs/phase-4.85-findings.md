# Phase 4.85 agentic output review: cheapshark-pp-cli

Status: WARN (2 warnings, Wave B: non-blocking). 4/5 sampled commands passed; `watch check` sample skipped (mutates local state).

1. format-bugs (warning, FIXED): `deals list --agent` compact mode kept only title/internalName/steamRatingCount and dropped price and store. The compact allowlist in internal/cli/deals_list.go now keeps title, dealID, gameID, storeID, salePrice, normalPrice, savings.
2. format-bugs (warning, ACCEPTED): `price` (from /games cheapestPriceEver) and `verdict` (from /deals cheapestPrice) can show different all-time-low dates for the same game. Both values are faithful to their CheapShark endpoint; the API itself disagrees. Left as is and noted here.

Passed: query relevance (portal 2 -> gameID 36), compare returns all requested IDs, --store steam,gog returns both stores, redirect links well-formed, pctAboveLow math correct.
