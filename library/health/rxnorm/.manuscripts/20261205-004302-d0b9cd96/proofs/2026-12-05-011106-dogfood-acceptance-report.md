Acceptance Report: rxnorm
  Level: Full Dogfood
  Tests: 262/262 passed (188 rows skipped by runner rules: no positional, mutating framework commands, dry-run honouring, blocked fixtures)
  Failures (first run): card and valueset error_path exited 0 on invalid input
  Fixes applied: 2 (CLI fix)
    - card rejects low-confidence approximate matches (score < 7.5) with exit 3
    - valueset exits 3 when the class has no members
  Printing Press issues: 0
  Gate: PASS
