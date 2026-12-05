# Phase 4.85 agentic output review: swiss-transport

Sampled live output of next, price, transfers, delays, follow, coach, last.

| # | Finding | Severity | Fix |
|---|---------|----------|-----|
| 1 | `follow 707` returned 11 unrelated trips (buses, cableways share number 707) with no ordering | error | Category filter for "IC 707" style queries; trains and still-running trips sort first; stderr note when several trips share a number |
| 2 | `duration_min` disagreed with depart/arrive times shown in the row (API duration counts from walk start) | warning | `scheduledMinutes` derives minutes from the row's own departure and arrival |

Both fixed and re-verified live: `follow "IR 707"` returns the single IR train; duration matches row times. Unit tests added (splitTrainQuery, scheduledMinutes). go test: pass.
