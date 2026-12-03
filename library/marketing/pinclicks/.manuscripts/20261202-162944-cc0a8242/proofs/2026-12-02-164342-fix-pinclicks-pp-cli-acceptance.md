Acceptance Report: pinclicks
  Level: Full Dogfood
  Tests: 147/147 passed (final run); first run 146/150 passed
  Auth: cookie session injected via PINCLICKS_CONFIG (sandboxed HOME), read-only matrix
  Failures (first run, all fixed):
    - annotations top / keywords opportunity / pins brief / rankings history: error_path expected non-zero exit for "__printing_press_invalid__", got 0
  Fixes applied: 2
    - CLI fix: commands now print their JSON result and exit 3 (not found) when no data exists at all (rankings history for an untracked keyword; annotations top / pins brief / keywords opportunity when every keyword yields no top-pin data).
    - CLI fix: annotations top, pins brief and keywords opportunity carry pp:no-error-path-probe — Pinterest search fuzzy-matches any string (the probe token returned 25 real "printing press" pins), so an arbitrary keyword is valid input, matching the generated keyword endpoint commands.
  Printing Press issues: 1
    - Live dogfood error_path probe assumes an arbitrary token is invalid input for every positional; search/query positionals on fuzzy-search sites are always valid. Novel-command scaffolds could default pp:no-error-path-probe for keyword/query positionals.
  Hollow features: none (all 7 novel commands + pins stats passed live happy paths)
  Gate: PASS
