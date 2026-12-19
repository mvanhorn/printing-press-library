# Phase 4.85 output review (yir-pp-cli)

Path: scorecard --live-check --json, reviewed directly (the sub-skill is not installed in this harness; same prompt contract applied by hand).
review_status: pass. Samples: shop pass, ledger pass, run skipped (mutating, needs --allow-destructive).

Checks:
1. Query intent: shop returned the three requested models, all available, ranked by expected_amount. No unrelated rows.
2. Format: no entities or mojibake; amounts are decimal strings as the gateway sends them.
3. Aggregation: 3 of 3 requested models present.
4. Ranking: 0.003 < 0.005 < 0.0075 ascending; official reference shown only where the catalog has one.

Findings (warning):
- check: output fields under --agent. shop --agent dropped price_difference_percent_min/max (compact mode keeps only listed keys). Fixed: both keys added to the keep list.
- check: ledger freshness. A row recorded right after the job finished shows billing_status pending and charged 0.000. Expected (billing settles after the job); the ledger Long help already says to rerun wait <id> to refresh. No change.

---OUTPUT-REVIEW-RESULT---
status: WARN
findings:
- check: output fields under --agent
  severity: warning
  description: shop --agent dropped the price-difference fields
  suggestion: keep price_difference_percent_min/max in compact output (fixed)
---END-OUTPUT-REVIEW-RESULT---
