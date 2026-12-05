# citybikes-pp-cli shipcheck

## Run 1
- verify PASS 100% (33/33) but EXEC 2/3 for nearest, stations, summary, trip under mock (mock returns {"id": 1, ...} without the "network" envelope and with a numeric id).
- validate-narrative FAIL: ran a stale build/stage binary (unknown flag --city/--limit/--network/--gbfs on hand-written commands). Known generator issue.
- dogfood PASS (WARN: 3 dead generated helpers), verify-skill PASS, scorecard 88/100.

## Fixes
- Parsers accept numeric ids (flexString) and an unwrapped network body; catalog accepts a bare array.
- Removed stale build/stage before re-running.
- Removed dead generated helpers requiredInputWaived, hasChangedLocalFlags, retainCLIQueryParams from helpers.go.

## Run 3 (final)
- verify PASS, validate-narrative PASS, dogfood PASS, workflow-verify PASS, apify-audit PASS, verify-skill PASS, scorecard PASS.
- Scorecard 91/100 Grade A (dead code 4/5). Sample output probe 5/5.
- Novel features 5/5 built.

## Verdict
ship
