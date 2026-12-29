# Mealie shipcheck

## Result
| Leg | Loop 1 | Loop 2 |
|---|---|---|
| verify | PASS | PASS (235/235, 0 critical) |
| validate-narrative | FAIL (stale staged binary lacked `plan week`) | PASS |
| dogfood | FAIL (naming: `app info`) | PASS |
| workflow-verify | PASS | PASS (no manifest, skipped) |
| apify-audit | PASS | PASS |
| verify-skill | PASS | PASS |
| scorecard | 95/100 | 97/100, grade A |

Live sample probe, loop 2: 5/5 passed, 3 skipped. Loop 1 failures were a missing MEALIE_BASE_URL.

## Fixes
- Renamed `app info` to `app get` in the spec overlay and regenerated; 21 hand-written files preserved.

## Behavior
Every novel command was run against the live v3.33.0 instance with `pp-test` data (see build log).

## Recommendation
ship (pending the live dogfood matrix)
