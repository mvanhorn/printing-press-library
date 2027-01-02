# Shipcheck: themealdb-pp-cli

Loop 1: 7/7 legs PASS, scorecard 91/100 Grade A; sample output probe 6/7 (similar failed when target meal not in mirror).
Fix: similar now looks up a target missing from the mirror live (data-source auto).
Loop 2: 7/7 legs PASS, scorecard 91/100 Grade A, sample probe 7/7.

```
Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         29.5s
  validate-narrative  PASS    0         526ms
  dogfood           PASS    0         6.461s
  workflow-verify   PASS    0         43ms
  apify-audit       PASS    0         101ms
  verify-skill      PASS    0         9.507s
  scorecard         PASS    0         7.248s

Verdict: PASS (7/7 legs passed)
  Total: 91/100 - Grade A
```

Verdict: ship
