# Shipcheck: languagetool-pp-cli
- Loop 1: FAIL 3/7 (validate-narrative stale stage binary; dogfood 4 dead generated helpers + unverified hosts api.languagetoolplus.com/json.schemastore.org; verify-skill variadic `<x...>` Use strings read as 1 required arg). Scorecard 88/100.
- Fixes: Use strings to `<x> [x...]`; removed dead generated helpers (orphaned by replacing generated check); dropped premium host from public-host detection and the SARIF $schema URL; `changed` returns an empty result with a note outside a git repo (live sample probe ran in a non-repo dir).
- Loop 2: FAIL 1/7 (unverified host docs.oasis-open.org; 3 cascade dead helpers). Fixed.
- Final: PASS 7/7 (verify, validate-narrative, dogfood, workflow-verify, apify-audit, verify-skill, scorecard). Scorecard 90/100 Grade A. Sample output probe: pass. go test ./... green.
- Novel features sampled live: check, fix, words add/list/remove, stats, baseline save/diff, report (github, sarif), budget, changed: all returned correct output against api.languagetool.org.
- Verdict: ship
