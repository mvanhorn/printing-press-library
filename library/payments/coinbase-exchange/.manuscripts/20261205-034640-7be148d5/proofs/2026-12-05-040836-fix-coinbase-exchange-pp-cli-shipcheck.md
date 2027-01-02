# coinbase-exchange-pp-cli shipcheck

## Run 1
- Verdict FAIL 6/7: validate-narrative used a stale staged binary (unknown flag --min-volume); scorecard 93/100 A; sample probe 6/7 (compare printed [] without local candles); 3 dead generated helpers.

## Fixes
- compare: no-mirror path now returns one row per requested product with a backfill note instead of [].
- Removed dead generated helpers hasChangedLocalFlags, requiredInputWaived, retainCLIQueryParams, retainExplicitQueryParams (helpers.go).

## Run 2
```
  Total: 95/100 - Grade A
  Passed: 7/7  (100% pass rate, 0 skipped)
Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         21.776s
  validate-narrative  PASS    0         779ms
  dogfood           PASS    0         8.984s
  workflow-verify   PASS    0         44ms
  apify-audit       PASS    0         116ms
  verify-skill      PASS    0         34.362s
  scorecard         PASS    0         9.648s

Verdict: PASS (7/7 legs passed)
```

Post-run dogfood: dead functions 0 (PASS).

Before/after verify: PASS / PASS. Scorecard 93 -> 95.

## Verdict: ship
