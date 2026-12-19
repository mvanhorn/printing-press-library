Manifest transcendence rows: 5 planned, 5 built. Phase 3 will not pass until all 5 ship.

# cheapshark-pp-cli build log

## Built
- Generated endpoint surface (7): deals list/get, games list/get/multi, stores list/last-change. Alerts endpoints dropped (third-party email writes).
- price (hand-code): /games search + best-match + /games?id + store names + all-time low + CheapShark redirect links.
- compare (hand-code): titles/IDs resolved, one /games?ids batch (max 25), percent above low, --by-store single-store totals, fetch_failures envelope.
- verdict (hand-code): dealID or redirect URL, AT_LOW / NEAR_LOW / CHEAPER_ELSEWHERE / ABOVE_LOW / NO_HISTORY labels.
- watch add/list/rm/check (hand-code): local SQLite tables cheapshark_watchlist and cheapshark_watch_snapshots; check batches 25 per request and bypasses the response cache.
- deals list --store (hand edit of generated deals_list.go): store names/aliases/prefixes resolved to IDs via cached /stores.
- client: normalizeQueryValue unescapes pre-encoded dealIDs on /deals id (prevents %252B double-encoding that returns []); UserAgent var set to cheapshark-pp-cli/<build version>.

## Deferred
- None of the approved rows. Cache freshness (cache.enabled) intentionally left off: deals are hourly-volatile and the API blocks bulk catalog refreshes.

## Skipped body fields
- None (all endpoints are GET with query params).

## Generator limitations found
- Same-path endpoints distinguished only by query params (/deals list vs ?id, /games list vs ?id vs ?ids, /stores vs ?lastChange) needed separate endpoint keys; generator handled it.
- Pre-encoded ID values returned by an API are double-encoded by the generic query encoder; needed a client hand patch.
- required_headers User-Agent is baked as a literal version string, so it drifts from the ldflags version; patched to a var.
- dogfood reports 2 dead generator helpers (endpointPositionalArgs, retainCLIQueryParams).
