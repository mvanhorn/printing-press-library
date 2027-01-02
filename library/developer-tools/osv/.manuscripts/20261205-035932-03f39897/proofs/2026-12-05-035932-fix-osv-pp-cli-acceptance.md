Acceptance Report: osv
  Level: Full Dogfood (live, api.osv.dev, keyless)
  Tests: 110/110 passed (84 skipped by the runner: error paths for commands without a required positional, and framework rows)
  Failures: none on final run
  Fixes applied: 2
    - query: added real happy-path fixture (lodash 4.17.15) and examples; bare query returns HTTP 400 by design
    - v1experimental osv-query-ubuntu-package-mapping: added fixture (Ubuntu:22.04:LTS, libssl3)
  Printing Press issues: 2
    - generated Example for body-only POST endpoints is the bare command, which the API rejects
    - x-happy-args in OpenAPI must be a string; an array is ignored with a warning
  Gate: PASS

## Review fixes (PR review round 1)

- fixes: the minimum safe version is re-checked against OSV and advanced through fix events until a version with no advisories is found; otherwise no target is reported.
- exposed: dependency advisories are hydrated and their aliases matched, so a CVE that exists only as a GHSA alias still matches.
- query: next_page_token is kept (stderr notice and --agent meta) and --all follows every page.
- npm v1 lockfiles: iterative walk with no depth cap; exceeding the dependency cap is an error.
- gate: status is incomplete (exit 5) when advisories could not be fetched.
- PyPI: full PEP 440 ordering (epoch, release, pre, post, dev).
- Regression tests: osv_review_test.go. Full live dogfood after the fixes: 110 pass, 0 fail.

## Review fixes (PR review round 2)

- fixes: the safe-version search returns an explicit status (safe, no_fix_available, search_incomplete). Reaching the step limit is reported as search_incomplete with the last version checked and the advisories still affecting it, never as no fix available.
- Each step moves to the highest fix any blocking advisory names above the current candidate, so the candidate only moves up.
- Regression tests: TestResolveSafeVersionThreeRounds, TestResolveSafeVersionRoundCap. Full live dogfood after the fixes: 110 pass, 0 fail.

## Review fixes (PR review round 3)

- fixes: a capped safe-version search reports the last version actually checked together with that version's own blocking advisories, plus the unchecked next candidate separately (next_candidate_version).
- Regression test: TestResolveSafeVersionRoundCap (caps of 1 and 2 rounds). Full live dogfood after the fix: 110 pass, 0 fail.
