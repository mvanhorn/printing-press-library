Acceptance Report: binance
  Level: Full Dogfood (live, keyless data-api.binance.vision)
  Tests: 148/148 passed (120 matrix entries skipped/unverified by the runner as non-runnable variants)
  Novel features checked: 5/5 (movers, book, rules, pulse, candles)
  Failures: none
  Fixes applied before this run: phase 4.85 output review and phase 4.95 code review fixes (see phase-4.85-findings.md, phase-4.95-findings.md)
  Printing Press issues for retro:
    - optional query param present on most endpoints (symbol) was classified global and dropped
    - markdown-table description became the command Short
    - README config path used the spec title slug
    - generated which.go not gofmt clean
  Gate: PASS
Shipcheck re-run after fixes: 7/7 legs PASS (shipcheck-run3.txt).
