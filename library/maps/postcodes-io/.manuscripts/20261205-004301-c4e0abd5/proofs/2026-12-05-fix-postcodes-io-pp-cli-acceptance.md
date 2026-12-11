Acceptance Report: postcodes-io
  Level: Full Dogfood (dogfood --live --level full)
  Tests: 157/157 passed (118 matrix rows skipped by the runner: mutation-only paths, no-dry-run, optional positionals)
  Failures (first live run, all fixed):
    - closest happy_path: runner merged the file Example args (--from depots.csv) with pp:happy-args --sites, exit 2. Fix: inline --sites example first.
    - enrich happy_path/json_fidelity: same merge (customers.csv + --postcodes), exit 2. Fix: inline --postcodes example first.
    - places get: placeholder happy-args code=example0000000000000 returned 404. Fix: real OS Open Names code osgb4000000074553605 (Ryde).
    - postcodes validate / autocomplete error_path: API returns HTTP 200 with result false/null for invalid input, so exit 0. Fix: pp:no-error-path-probe annotation (documented opt-out; API contract defines no error).
    - rollup hollow: first Example used a file fixture. Fix: inline --postcodes example first.
  Fixes applied: 5
  Printing Press issues: 2
    - Live dogfood merges the first Example's positional/file args with pp:happy-args flags, producing mutually exclusive input combinations.
    - Generated places get happy-args uses a synthetic example0000000000000 id even though the spec examples include real codes.
  Gate: PASS
