# Phase 4.85 agentic output review (flow-pp-cli)

Source: scorecard --live-check (isolated home, imported session cookies, read-only), 7 samples, review_status pass.
Reviewed pass samples: reconcile, watch, queue estimate, credits runway, pace, spend (queue collect skipped by the probe).

Findings (Wave B: warnings only)
- check: format / sample plausibility
  severity: warning
  description: `queue estimate shots.json --agent` sample is the usage text, because the example file does not exist in the probe's working dir (missing file is a usage error, exit 2, as designed).
  suggestion: none needed in code; behaviour on a real file was verified by unit tests and a live run on a temp queue file.
- Checks 1, 3, 4: not applicable (no query, source fan-out or ranking commands among samples). credits runway arithmetic spot-checked: 50 credits, 9 per 3 s clip = 5 clips, 5 left over. Correct.
- Empty local results (reconcile, spend, watch, pace) are plausible: the account has one empty project and no generations.

---OUTPUT-REVIEW-RESULT---
status: WARN
findings:
- check: sample-plausibility
  severity: warning
  description: queue estimate sample shows usage because the example's shots.json does not exist in the probe dir.
  suggestion: none; missing-file usage error is intended.
---END-OUTPUT-REVIEW-RESULT---
