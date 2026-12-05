# piloterr-pp-cli shipcheck

Command: cli-printing-press shipcheck --dir <working>/piloterr-pp-cli --spec research/piloterr-spec.json --research-dir <run>

## Final result (loop 2): PASS, 7/7 legs
| leg | result |
|---|---|
| verify | PASS, 100% (63/63, 0 critical) |
| validate-narrative | PASS (strict, full examples) |
| dogfood | PASS, novel features 7/7 planned and found |
| workflow-verify | workflow-pass (no workflow manifest) |
| apify-audit | PASS |
| verify-skill | PASS |
| scorecard | 94/100, Grade A |

Scorecard gaps: Insight 4/10, Cache Freshness 5/10, Auth Protocol 8/10, MCP Quality 8/10.
Live sample probe: 1/5 passed, 2 skipped; the 4 failures are HTTP 401 because no API key is available in this session (by design, the user runs every live test). Behavior is covered by the user's phase 18 live dogfood.

## Loop 1 blockers and fixes
- verify-skill FAIL (4 errors): `fetch --start` reported as undeclared because the ladder flags were declared through a shared helper with pointer arguments, which the static scanner does not see. Fix: flags declared inline in fetch.go and serp_pages.go.
- Before loop 1 (phase 3 gate): dogfood host-provenance check read field paths such as `location.city` as hostnames; field paths now use `/` separators, and example hosts are listed in research/documented-urls.txt.

## Before / after
- verify pass rate: 100% -> 100%
- scorecard: 94 -> 94
- legs: 6/7 -> 7/7

## Ship recommendation: ship
All ship-threshold conditions hold; no known functional bug in shipping-scope features. Live behavior is pending the user's phase 18 run.

## Rerun after the review fixes (phases 4.8 to 4.95)

Verdict: PASS, 7/7 legs (verify, validate-narrative, dogfood, workflow-verify, apify-audit, verify-skill, scorecard). Scorecard 94/100, grade A. Scorecard live samples return 401 without a key, as before; the live matrix runs in phase 5 with the user's key.
