# postcodes-io-pp-cli shipcheck

## Run 1
- Legs: verify PASS, validate-narrative PASS, dogfood PASS, workflow-verify PASS, apify-audit PASS, verify-skill FAIL, scorecard PASS. Verdict FAIL (1/7).
- Scorecard 91/100 A. Live sample 5/6 (check exited 3 on its own example).
- Blockers: verify-skill positional-args on `locate <place name>` (Use string parsed as 2 tokens); `check` exited 3 by default when any input was not valid.

## Fixes
- locate: Use changed to `locate <place>`.
- check: exit 3 moved behind `--strict`; default report exits 0.

## Run 2
- All 7 legs PASS. Verdict PASS (7/7). Scorecard 89/100; live sample 2/6 with 4 x "timed out after 10s" while ~30 parallel lanes loaded the machine (scorecard leg took 2m45s). Same commands measured at 0.03-0.8s immediately after.

## Scorecard rerun (standalone, --live-check)
- 91/100 Grade A. Live sample 6/6 (100%).

## Verify pass rate
- verify PASS in both runs.

## Verdict: ship
