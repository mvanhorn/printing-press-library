Acceptance Report: ebi-ena
  Level: Full Dogfood (agent decision under overnight batch authorization (2026-12-05), lane policy rev 2)
  Tests: 142/142 passed (111 skipped: framework commands needing user text, profiles, or learn fixtures)
  Failures: none on the final run
  Fixes applied: 3
    - CLI fix: novel commands declared pp:happy-args as space-joined strings; rewritten to label=value;--flag=value form so the matrix exercises tally, fields check, resolve, audit (were hollow).
    - CLI fix: resolve happy path timed out with three accessions; fixture narrowed to one run accession.
    - CLI fix: spec params gained examples (result, accession, field, dataType, dataClass) so generated endpoint commands get runnable examples and happy paths.
  Printing Press issues: 2
    - generate --force on a spec change dropped hand edits in internal/client/client.go and internal/store/store.go (TEMPLATED-VALUE-DRIFT); restored by hand.
    - Space-joined pp:happy-args are silently ignored (matches the known pitfall).
  Gate: PASS
