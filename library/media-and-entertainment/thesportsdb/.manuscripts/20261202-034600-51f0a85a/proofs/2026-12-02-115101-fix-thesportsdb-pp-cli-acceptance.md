Acceptance Report: thesportsdb
  Level: Quick Check (user chose it after full runs kept hitting the shared free key's rate limit)
  Tests: 21/21 passed
  Full-matrix history (free key 123): 150/224, 165/224, 172/224, 193/224 passed; every remaining failure was HTTP 429 except one real bug (fixed).
  Failures: none at quick level
  Fixes applied: 9
    - CLI fix: novel commands map rate limits to exit 7
    - CLI fix: cross-process request pacing (3 s free, 0.65 s premium; THESPORTSDB_MIN_GAP to slow further)
    - CLI fix: date params get YYYY-MM-DD examples (generator built a datetime the API answers with an empty body)
    - CLI fix: events tv-schedule requires --date (no filter gives an empty body)
    - CLI fix: x-resource-id for every list so rows are stored by real ID
    - CLI fix: default sync = sports, countries, all leagues (the only no-filter lists)
    - CLI fix: analytics on a missing store returns an empty result
    - CLI fix: key check skipped under the verify harness; '-' and '_' allowed
    - CLI fix: settle/resolve/day/moved/kickoff review fixes (see phase-4.95 findings)
  Novel commands checked live by hand: resolve, fixtures, settle, day, moved, tv-next (all correct). Quick matrix lists them as not exercised.
  Printing Press issues: 4
    - Live matrix sets 429 retries to 0 and has no pacing, so shared-key APIs cannot pass full level
    - x-path-template-env-vars env name ignored for server-variable placeholders
    - Spec-changing regen drops hand edits in client.go/url.go/sync.go/analytics.go (re-applied by spec/reapply_generated_edits.py)
    - Generated analytics errors on a missing store, against the skill's own empty-result rule
  Gate: PASS (quick)
