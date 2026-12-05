Acceptance Report: tfl
  Level: Full Dogfood (live, anonymous TfL API, no app key)
  Tests: 281/281 passed
  Proof-covered: changed (changed-proof.md, disposable --db sandbox)
  Failures: none on the final run
  Fixes applied: 9
    - 429 handling under dogfood/verify: up to 2 honored Retry-After retries (was 0)
    - doctor/auth status treat optional TFL_APP_KEY as optional (exit 0, INFO)
    - severity ranking for TfL codes above 10; fixed-width snapshot timestamps; bikes/next/disrupted fixes (phase 17)
    - corrected happy-args/examples: line timetable (piccadilly), place get-by-geo (lat/lon/radius), stop-point direction-to
    - Examples on refused alias commands line route line-line-by-ids / line-sequence
    - pp:no-error-path-probe on vehicle arrivals (TfL answers 200 [] for unknown vehicle ids)
    - dropped occupancy list: /Occupancy/CarPark returns HTTP 500 upstream on every call
  Printing Press issues: 5
    - generated client sets 0 retries under dogfood, so keyless rate-limited APIs fail 429 in the matrix
    - doctor/auth status ignore x-auth-optional (missing optional key reported as ERROR / exit 4)
    - README config path uses the API display-name slug (transport-london-unified-pp-cli) instead of the CLI name
    - generator emits refused-alias subcommands without Examples, failing the help check
    - output-review live-check classifies read-only novel commands as mutating and skips them
  Gate: PASS
Decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.

Post-review rerun (Greptile findings on PR 2535): live commands bypass the cache, changed honors TFL_NO_LOCAL_DATA,
commute expands explicit HUB ids, line status line takes one date pair. Full live dogfood rerun after a TfL
anonymous rate-limit cooldown; result recorded in phase5-acceptance.json.
