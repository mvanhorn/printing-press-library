# Phase 4.95 local code review: cheapshark-pp-cli

Round 1 of 3 (independent reviewer over hand-authored files). 0 high, 2 medium, 13 low.

Fixed:
- M1 compare: games with no current deals counted as $0 in cheapestTotal. Now recorded in fetch_failures and excluded.
- M2 price: unparseable deal price became $0 and sorted first. Now skipped.
- L3 verdict: NaN sale price now NO_HISTORY; a recorded free all-time low with a paid sale is ABOVE_LOW (was NO_HISTORY). Tests updated.
- L4 verdict: unknown dealID (HTTP 404) now exits 3 "no deal found" instead of the generic 404 hint.
- L5 watch add: unknown gameID (HTTP 404) now exits 3 "no game with gameID".
- L7 compare --by-store: tie-break on storeID for deterministic order.
- L8 compare: skips /games and /stores calls when no input resolved.
- L14 verdict: redirect URLs with a raw '+' in dealID parsed from RawQuery.
- L15 client: removed unconditional User-Agent set so CHEAPSHARK_USER_AGENT override works; default stays cheapshark-pp-cli/<version>.

Accepted (low, documented behavior or bounded):
- L6 all-digit input treated as gameID (documented in help).
- L9 watch check batches grow with list size (25 per request, client limiter paces).
- L10/L11/L12/L13 watch local-state edge cases (partial snapshot on later batch decode error, NaN low stored as 0, target echo on re-add, rm JSON when DB missing). Local-only, no remote impact.
- Reported client test failure (TestPlatformRateLimitRetriesSafeRequestAndRecordsMetadata) did not reproduce: go test -count=1 ./internal/client passes.

Verification: go vet clean, go test ./internal/cli ./internal/client pass, live spot checks of verdict/compare/watch add not-found paths (exit 3) and deals list --agent compact fields.
