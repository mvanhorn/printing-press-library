Acceptance Report: opendatasoft
  Level: Full Dogfood (dogfood --live --level full, keyless public portals)
  Tests: 143/143 passed (run 1: 137/143)
  Failures (run 1, all fixed):
    - catalog export-csv: --json --dry-run printed {"dry_run":true} without action; now stamped with action:get
    - catalog export-datasets / export-dcat: --json refused binary download; now returns {content_type, bytes, body|body_base64}
    - catalog export-records: recipe used dataset-specific fields, fixture swapped the dataset; recipe/example now uses --limit 100
    - has-field: no-match exited 0; now exits 3 (not found) after printing []
  Fixes applied: 4 (plus 9 from phase 4.95 and 1 from phase 4.85)
  Printing Press issues: 3
    - text-response commands do not stamp the dry-run action
    - binary-response commands refuse --json, which dogfood json_fidelity then fails
    - happy-path fixture substitution keeps dataset-specific flags from recipes
  Gate: PASS
Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.

Re-run after review fixes (2026-12-05, agent output fidelity): dogfood --live --level full, 141/141 passed, 0 failed. Gate: PASS
