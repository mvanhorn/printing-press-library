# xkcd-pp-cli shipcheck

## Loop 1
- Verdict FAIL 6/7: validate-narrative reported quickstart 'xkcd-pp-cli sync' MISSING; standalone validate-narrative against a fresh build passed 9/9. No source change between loops.
- Scorecard 88/100 Grade A.

## Loop 2 (final)
```
Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         11.45s
  validate-narrative  PASS    0         925ms
  dogfood           PASS    0         4.461s
  workflow-verify   PASS    0         140ms
  apify-audit       PASS    0         129ms
  verify-skill      PASS    0         15.749s
  scorecard         PASS    0         2.562s

Verdict: PASS (7/7 legs passed)
139:  Total: 88/100 - Grade A
146:  Passed: 5/5  (100% pass rate, 2 skipped)
```

## Fixes applied before shipcheck
- Removed 4 generator-emitted dead helpers in helpers.go; removed unused rejectLiveSource; UA string without a non-research host.

## Behavioral samples (live, full archive synced)
- relevant 'password strength' -> #936 Password Strength first; refs flags title_mismatch, out_of_range (99999), missing (404); cite 927 md; on-this-day 12-04 lists 8 comics incl. #3333; fresh reports #3333 with no cursor; download 614 66677 bytes; mirror --max 2 downloaded 2.

Verdict: ship
