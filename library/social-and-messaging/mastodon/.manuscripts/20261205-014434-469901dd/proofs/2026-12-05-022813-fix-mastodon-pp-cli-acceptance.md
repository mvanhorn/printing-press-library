Acceptance Report: mastodon
  Level: Full Dogfood (agent decision under overnight batch authorization (2026-12-05), lane policy rev 2)
  Tests: 221/221 passed (146 skipped by the runner: mutating framework commands, dry-run-only rows, no-positional error paths)
  Failures: none on final run
  Fixes applied: 6
    - timelines public: added --instance host flag and fixture (mastodon.social rejects the anonymous public timeline with 422)
    - tags get / timelines tag / tags pulse: unknown hashtag (Mastodon returns an empty id) now exits 3 not-found
    - tags cooccur: no-results stays exit 0 with a stderr sync hint; marked pp:no-error-path-probe (any tag is a valid local query)
    - pp:happy-args fixtures for thread, spread, tags pulse, tags cooccur so novel commands are exercised live
    - spread: Link-header paging (fixed in phase 4.85)
    - review fixes from phase 4.95
  Printing Press issues: 2
    - novel scaffolds default "mcp:read-only": "false" for read-only commands
    - novel host check requires discovery/documented-urls.txt even when the brief names the hosts
  Gate: PASS
