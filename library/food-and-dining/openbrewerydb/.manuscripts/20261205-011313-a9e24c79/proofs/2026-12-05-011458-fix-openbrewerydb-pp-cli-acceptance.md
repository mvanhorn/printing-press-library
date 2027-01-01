Acceptance Report: openbrewerydb
  Level: Full Dogfood (live, keyless API)
  Tests: 122/122 passed (106 skipped rows are framework commands without fixtures: profile, learnings, feedback, export, recall; mutating-command guards)
  Novel features: near, crawl, pick, gaps, hotspots, changes all ran happy path live; no hollow features
  Failures: none
  Fixes applied: 2
    - CLI fix: breweries get happy-args pointed at a placeholder UUID; set to a real public brewery id
    - CLI fix: changes marked pp:preview-happy-path so the read-only default path runs live (only --save-baseline writes, and only locally)
  Printing Press issues: 2
    - generator emits placeholder UUID in pp:happy-args for get-by-id endpoints, so the row is always blocked-fixture
    - mcp:read-only-unless-flags commands are treated as mutating by live dogfood and forced to --dry-run (hollow) unless annotated pp:preview-happy-path
  Gate: PASS
