# alphafold-db-pp-cli shipcheck

Command: cli-printing-press shipcheck --dir <cli> --spec research/alphafold-db-spec.json --research-dir <run>

```
Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         13.496s
  validate-narrative  PASS    0         1.375s
  dogfood           PASS    0         5.687s
  workflow-verify   PASS    0         82ms
  apify-audit       PASS    0         142ms
  verify-skill      PASS    0         21.799s
  scorecard         PASS    0         7.056s

Verdict: PASS (7/7 legs passed)
```

Scorecard: 87/100 Grade A. Live sample probe 5/5. Top blockers: none. Fixes applied before shipcheck: FASTA sequence-line parsing in batch/version-check (unit test), mouse vs human accession in AlphaMissense examples. Loops: 1.

Final ship recommendation: ship
