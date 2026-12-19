# Phase 4.95 local code review: aviationweather-pp-cli

Review path: direct subagent dispatch (combined correctness, security, maintainability reviewer), go vet + go test -race clean.

Autofix summary: 8 findings autofixed in place in round 1 (edge-aware hazard corridor test, geometry_unknown advisories kept instead of dropped, M/P visibility prefixes, --corridor lower bound, --pirep-age bounds, latest METAR in crosswind, --eta/--pad vs --from/--to conflict, rune-safe truncation). Regression tests added in awc_common_test.go.

Accepted, not fixed (low, documented):
- categories --bbox is validated by AWC (HTTP 400 surfaces as a usage error) rather than locally.
- alternates sends all in-radius station IDs in one GET; the 250 NM radius cap keeps the list within AWC's 400-entry limit.
- brief route sampling assumes routes do not cross the antimeridian.

Template-shape retro candidates: none. Out-of-scope retro candidates: none.
Convergence: findings cleared at round 1.
Post-fix /simplify skipped for the lane time box.
