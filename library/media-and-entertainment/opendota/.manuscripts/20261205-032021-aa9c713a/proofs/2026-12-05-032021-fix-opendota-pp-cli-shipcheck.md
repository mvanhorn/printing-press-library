# opendota-pp-cli shipcheck proof

## Loop 1
- validate-narrative FAIL: recipe used nonexistent 'matches get'; fixed to 'matches <match_id>' in research.json, README.md, SKILL.md, matches summary Long text.
- verify PASS 82/82 (mock exec of draft/whois/benchmarks non-critical on mock data).

## Loop 2 (final)
Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         50.548s
  validate-narrative  PASS    0         917ms
  dogfood           PASS    0         10.803s
  workflow-verify   PASS    0         193ms
  apify-audit       PASS    0         242ms
  verify-skill      PASS    0         28.522s
  scorecard         PASS    0         18.495s

Verdict: PASS (7/7 legs passed)
  Total: 96/100 - Grade A
Sample Output Probe (live command sample)
  Binary refresh: rebuilt (staged binary was older than Go sources)
  Review: pass
  Passed: 6/6  (100% pass rate, 0 skipped)
