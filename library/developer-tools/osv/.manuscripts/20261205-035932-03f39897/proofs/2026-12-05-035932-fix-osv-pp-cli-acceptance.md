Acceptance Report: osv
  Level: Full Dogfood (live, api.osv.dev, keyless)
  Tests: 110/110 passed (84 skipped by the runner: error paths for commands without a required positional, and framework rows)
  Failures: none on final run
  Fixes applied: 2
    - query: added real happy-path fixture (lodash 4.17.15) and examples; bare query returns HTTP 400 by design
    - v1experimental osv-query-ubuntu-package-mapping: added fixture (Ubuntu:22.04:LTS, libssl3)
  Printing Press issues: 2
    - generated Example for body-only POST endpoints is the bare command, which the API rejects
    - x-happy-args in OpenAPI must be a string; an array is ignored with a warning
  Gate: PASS
