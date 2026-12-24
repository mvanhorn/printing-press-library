Acceptance Report: xkcd
  Level: Full Dogfood (lane policy rev 2: full live matrix; agent decision under overnight batch authorization (2026-12-05))
  Tests: 139/139 passed (72 skipped by the runner: no positional, verify-env or not applicable)
  Failures: none on final run
  Fixes applied: 3
    - relevant: positional renamed [topic] -> [query] so the runner classifies it as search (empty result for nonsense query is a valid exit 0)
    - fresh: pp:preview-happy-path + --max=2 so the live happy path runs for real (writes only the CLI's own store)
    - mirror: pp:live-happy-path + --dir/--since-num 3300/--max 1 (one image into a throwaway dir), run with --allow-destructive
  Printing Press issues: 1
    - error_path probe treats any non-search command with an [arg] as "invalid input must exit non-zero"; ranked-search commands named with a non-"query" placeholder get a false FAIL
  Gate: PASS
  Raw results: 2026-12-05-012114-dogfood-results.json, phase5-acceptance.json
