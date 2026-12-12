# ChartQuery shipcheck (phase 12)

Command: `cli-printing-press shipcheck --dir <tree> --spec research/chartquery-spec.json --research-dir <run>` (CHARTQUERY_API_KEY unset: mock verify, no live calls).

## Loop 1 (shipcheck-1.log)
- verify PASS, dogfood PASS (WARN: 3 dead helpers), workflow-verify PASS, apify-audit PASS, verify-skill PASS, scorecard PASS 84/100.
- validate-narrative FAIL: 3 full examples (plot -o, plot --title, refill -o) "unknown flag". Cause: build/stage/bin held a binary built before Phase 3. Fix: rebuilt build/stage/bin/chartquery-pp-cli and chartquery-pp-mcp by hand; validate-narrative: 10 commands resolved, full examples passed.

## Loop 2 (shipcheck-2.log)
| Leg | Result |
|---|---|
| verify | PASS, 100% (44/44, 0 critical) |
| validate-narrative | PASS (10 commands, full examples) |
| dogfood | PASS (verdict WARN: 3 dead generated helpers compactFields, paginatedGetWithResponsePath, retainCLIQueryParams) |
| workflow-verify | workflow-pass |
| apify-audit | PASS |
| verify-skill | PASS (flag-names, flag-commands, positional-args, canonical-sections) |
| scorecard | 84/100 Grade A (Dead Code 2/5, Cache Freshness 3/10, Vision 5/10) |

Before/after: verify 100% -> 100%; scorecard 84 -> 84; validate-narrative FAIL -> PASS.
Novel features: planned 6, built 6 (plot, build, refill, shares, spend, label lint).
Sample output probe: 3/3 pass, 3 skipped.

Known gaps carried to review: generated renderers with `--share --json` print "binary response cannot be rendered as structured output" (the share is still recorded; plot --share --json works) — generator template behavior.

Verdict: ship
