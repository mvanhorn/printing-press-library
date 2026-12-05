# osv-pp-cli shipcheck

Loop 1: FAIL (validate-narrative: 'vulns get' examples; generated command is 'vulns <id>'). Fixed research.json examples.
Loop 2: PASS 7/7 legs. Scorecard 80/100 Grade A. verify PASS (novel commands score 2/3 against the mock server, which cannot answer querybatch; live behavior verified directly).

Final recommendation: ship

```
  - MCP: 5 tools (5 public, 0 auth-required) — readiness: full

Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         7.916s
  validate-narrative  PASS    0         495ms
  dogfood           PASS    0         7.938s
  workflow-verify   PASS    0         40ms
  apify-audit       PASS    0         149ms
  verify-skill      PASS    0         15.036s
  scorecard         PASS    0         5.301s

Verdict: PASS (7/7 legs passed)
```

Loop 3 (after review fixes and docs fixes): PASS 7/7, 80/100 Grade A.
