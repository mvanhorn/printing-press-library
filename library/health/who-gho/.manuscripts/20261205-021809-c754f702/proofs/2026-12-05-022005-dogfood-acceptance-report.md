Acceptance Report: who-gho
  Level: Full Dogfood (live matrix)
  Tests: 142/142 passed (second run)
  Failures (first run): dimensions values error_path: API returns 200 [] for unknown dimension codes, so exit was 0
  Fixes applied: 1
    - internal/cli/dimension_validate.go: validates the dimension code against /Dimension before the request (exit 2 on unknown)
  Printing Press issues: 1
    - Generated positional lookups on APIs that answer unknown keys with 200 [] cannot pass error_path without a hand-written validator
  Gate: PASS
