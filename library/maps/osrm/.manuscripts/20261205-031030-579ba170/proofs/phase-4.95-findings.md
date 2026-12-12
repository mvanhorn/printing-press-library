# Phase 4.95 local code review: osrm-pp-cli

Review path: direct subagent dispatch with combined correctness, security and maintainability lenses over the hand-written files (osrm_helpers.go, closest.go, assign.go, tour.go, detour.go, directions.go, osrm_novel_test.go) and the root.go defaultRateLimit change.

Result: 0 P0, 2 P1, 7 P2. All fixed.

| # | Sev | File | Issue | Fix |
|---|-----|------|-------|-----|
| 1 | P1 | osrm_helpers.go | OSRM non-Ok codes arrive as HTTP 400, so the raw body reached the generic error path unsanitized | osrmCall reads the {code,message} from the 4xx body and returns the sanitized "OSRM <svc> returned <code>: <msg>" with exit 5; test stub now replies 400 |
| 2 | P1 | tour.go | Multi-trip responses were reported as one tour | Error when OSRM splits stops into several trips; validate waypoint_index is a permutation of 0..n-1 |
| 3 | P2 | detour.go | Null distance cells counted as 0; negative deltas rendered as "+-" | Missing distance -> -1 sentinel and "-"; signed formatting |
| 4 | P2 | osrm_helpers.go | Body with no code treated as success | Require code=="Ok" |
| 5 | P2 | assign.go, closest.go | Missing matrix silently reported everything unreachable | requireMatrix returns an API error |
| 6 | P2 | tour.go | --roundtrip=false silently overrode explicit --start any/--end any | Usage error |
| 7 | P2 | closest.go | Negative --limit accepted | Usage error |
| 8 | P2 | osrm_helpers.go | U+2028/U+2029 passed cleanRemoteText | Strip Zl and Zp |
| 9 | P2 | osrm_novel_test.go | Test helper named f; error path only covered HTTP 200 | Renamed osrmF; 400 NoRoute test asserts sanitized text and exit 5; added split-trip, detour and separator tests |

Verification: go vet clean, go test -count=1 ./... passed (1372 tests, 19 packages).
