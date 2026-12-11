Acceptance Report: geo-api-gouv
  Level: Full Dogfood (agent decision under overnight batch authorization (2026-12-05), lane policy rev 2)
  Tests: 126/126 passed (135 skipped/unverified rows are runner-classified, no failures)
  Novel features checked: 6 (resolve, rank, postcode-check, audit-codes, near, rollup)
  Failures: none on the final run
  Fixes applied: 3
    - CLI fix: novel local commands open the store read-only (no migrations/journal writes from read paths)
    - Printing Press issue: read-only store open failed permanently with SQLITE_READONLY_ROLLBACK (776) after a writer was killed mid-transaction (hot rollback journal). Fixed in internal/store by recovering the journal with a short read-write connection, then retrying. Repro: start `sync --resources communes`, kill -9 after ~5s, then `sqlite3 "file:data.db?mode=ro"` or any read-only command fails with 776.
    - Printing Press issue: auto-refresh mapped `communes list/get` to a full unpaginated 35k-row resource refresh before a filtered one-row query (timed out under load). communes removed from readCommandResources; live API serves filtered lookups.
  Gate: PASS
