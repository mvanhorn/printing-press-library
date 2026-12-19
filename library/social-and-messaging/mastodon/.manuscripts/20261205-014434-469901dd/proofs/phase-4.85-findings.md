# Phase 4.85 output review findings (mastodon)
status: WARN (3 warnings, all fixed)
1. spread paged favourited_by/reblogged_by with max_id = last account id; Mastodon pages these by an internal record id exposed only in the Link header, so the first page repeated. Fixed: follow rel="next" Link (same host only) and dedupe accounts by id. Re-verified live: 240 distinct boosters and favouriters over 3 pages.
2. trends compare omitted total_uses=0 (omitempty). Fixed: always emitted.
3. tags cooccur returned empty with no hint. Fixed: stderr hint to sync trends,timelines from an instance whose public timeline is open.
