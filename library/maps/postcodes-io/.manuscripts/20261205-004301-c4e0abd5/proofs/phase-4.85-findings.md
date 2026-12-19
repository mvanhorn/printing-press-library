# Phase 4.85 output review findings
status: WARN (3 warnings), all fixed in-session:
1. locate "Newport" picked a Highland village -> matches now ranked City > Town > Suburban Area > Village > Hamlet; other same-named places listed under `alternatives`. Verified: Casnewydd / Newport (City) wins.
2. check suggestions were alphabetical outcode starts -> terminated postcodes now suggest nearest live postcodes to their last known location; other inputs use sector-level autocomplete.
3. enrich marked terminated postcodes not_found -> misses are checked against /terminated_postcodes and marked pp_status=terminated.
Note from reviewer: live-check samples for enrich/closest/rollup reference example files that don't exist; reviewer re-ran with fixtures and outputs were correct.
