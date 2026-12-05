Acceptance Report: ban-adresse
  Level: Full Dogfood (live, data.geopf.fr/geocodage, keyless)
  Tests: 119/119 passed (113 matrix rows skipped by the runner as not applicable)
  Failures (first run, fixed):
    - batch --help: missing Examples section -> added parent Example
    - batch geocode dry_run_json: lead Example used --output, which the runner treats as an explicit output mode and so never appended --json -> lead Example now uses --json
  Fixes applied: 3
    - batch parent Example
    - batch geocode Example order
    - /search/csv chunks re-encoded comma-delimited with UTF-8 BOM (live spot check: semicolon file, chunk size 1, accented street -> ok)
  Printing Press issues: 1
    - live dogfood dry_run_json skips --json when a command's own local --output flag appears in its lead example (hasExplicitOutputMode)
  Gate: PASS
