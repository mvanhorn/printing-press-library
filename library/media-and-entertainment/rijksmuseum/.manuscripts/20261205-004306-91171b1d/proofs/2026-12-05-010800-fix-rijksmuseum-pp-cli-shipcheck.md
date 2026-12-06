# rijksmuseum-pp-cli shipcheck

## Runs
1. Loop 1: FAIL 3/7 legs (validate-narrative used a stale staged binary for hand-built object get/image; dogfood: 1 dead flag --max-age, 3 dead generated helpers, novel hosts not in research artifacts; verify-skill: 10 flag-commands findings because search filter flags were declared through a shared helper the static scanner cannot see). Scorecard 84. Sample probe 4/6 (rows and maker works timed out at 10s with --limit 20/25 examples under the 2 req/s auto limiter).
2. Loop 2: dogfood only (1 dead helper retainExplicitQueryParams, host evidence missing). Scorecard 86.
3. Final: PASS 7/7 legs. Scorecard 88/100 Grade A. Sample probe 6/6.

## Fixes applied
- Inlined search filter flag declarations into collection rows/histogram/wallpapers.
- Removed generator-emitted dead code: --max-age flag (no local store reads), requiredInputWaived, hasChangedLocalFlags, retainCLIQueryParams, retainExplicitQueryParams.
- Fixed entity help text truncated at the URL dot ("https://id.rijksmuseum.") in promoted_entity.go, which.go, SKILL.md, README.md, tools.go, tools-manifest.json and the spec.
- Recorded observed API/authority hosts in discovery/documented-urls.txt.
- Reduced example --limit to 5 for rows / maker works so examples finish inside the 10s probe.

## Verdict
ship

## Final shipcheck summary
```
Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         12.473s
  validate-narrative  PASS    0         795ms
  dogfood           PASS    0         8.908s
  workflow-verify   PASS    0         43ms
  apify-audit       PASS    0         140ms
  verify-skill      PASS    0         13.028s
  scorecard         PASS    0         14.545s

Verdict: PASS (7/7 legs passed)
  Total: 88/100 - Grade A
```
