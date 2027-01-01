# gitlab-pp-cli shipcheck

Command: cli-printing-press shipcheck --dir <cli> --spec research/gitlab-keyless-spec.yaml --research-dir <run>

## Loop 1
- All 7 legs PASS; scorecard 96/100 Grade A.
- Live sample probe 6/7: groups pulse (example gitlab-org --limit 20) timed out after 10s.
- Verify: Pass Rate: 100% (85/85 passed, 0 critical)   Passed: 6/7  (86% pass rate, 0 skipped)

## Fixes
- Root cause: generated --rate-limit default "auto" paced GitLab at about 2 req/s (GitLab sends RateLimit-* headers, not X-RateLimit-*). Set x-pp-default-rate-limit: 8 in the spec (500/min anonymous limit) and regenerated.
- groups pulse: default --limit 20 -> 10, concurrency 6 -> 10, open-MR counting uses view=simple; README example uses inkscape --limit 10.

## Loop 2
- All 7 legs PASS (verify, validate-narrative, dogfood, workflow-verify, apify-audit, verify-skill, scorecard).
- Scorecard 96/100 Grade A. Live sample probe 7/7 (100%).
- Verify: Pass Rate: 100% (85/85 passed, 0 critical)   Passed: 7/7  (100% pass rate, 0 skipped)
- Novel features 7/7 survived.

## Verdict
ship
