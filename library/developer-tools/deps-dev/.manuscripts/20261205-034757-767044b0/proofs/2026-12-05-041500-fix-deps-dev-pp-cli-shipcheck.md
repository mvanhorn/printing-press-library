# deps-dev-pp-cli shipcheck

## Run 1
- Legs: verify PASS, dogfood PASS (WARN: 1 dead flag maxAge, 3 dead generated helpers), workflow-verify PASS, scorecard 85/100 PASS; validate-narrative FAIL, verify-skill FAIL.
- Blockers: (1) validate-narrative used a stale staged binary (`--fail-on` unknown); (2) verify-skill could not parse `<a | b>` Use strings on affected/scorecard/identify; (3) live sample of `scorecard npm express --below 5` exited 4 by design.

## Fixes
- Use strings: `affected <advisory-id>`, `scorecard <project-id-or-system> [package]`, `identify <file-or-digest>...`.
- Scorecard narrative example changed to `scorecard npm express --agent` (the --below exit 4 is documented control flow, not a sample).
- Rebuilt staged binary.

## Run 2
- All 7 legs PASS (verify, validate-narrative, dogfood, workflow-verify, apify-audit, verify-skill, scorecard).
- Scorecard 85/100 Grade A. Live sample probe 8/8 novel features.
- Remaining WARN: dead generated root flag maxAge and 3 generated helpers (no sync resources in this CLI); generator-owned, not hand code.

## Behavioral samples (live, 2026-12-05)
- audit npm express 4.17.1: 7 of 50 nodes vulnerable (body-parser, path-to-regexp, qs ...), 0 fetch failures.
- affected GHSA-rhx6-c78j-4q9w: 1 hit from cached express graph; CVE alias resolves through cached advisory aliases.
- upgrade maven log4j-core 2.14.1: nearest clean 2.25.4 (8 advisories on current).
- identify sha1:5b8a3a77... -> npm left-pad 1.3.0.
- vet npm express left-pad @types/node@20.0.0 nonexistent: 3 rows + per-row not-found error.

Verdict: ship
