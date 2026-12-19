# cdc-data shipcheck

Command: cli-printing-press shipcheck --dir <working dir> --spec <run spec> --research-dir <run dir>

## Run 1
- Legs: verify PASS, validate-narrative PASS, dogfood PASS, workflow-verify PASS, apify-audit PASS, verify-skill FAIL (1), scorecard PASS (94/100 A).
- Blocker: verify-skill [flag-commands] README troubleshoot line paired the views command with --where.
- Fix: rewrote the narrative troubleshoot fix text in research.json and README.

## Run 2 (final)
- All 7 legs PASS. Scorecard 94/100 Grade A. Sample Output Probe 7/7 novel commands pass live.
- Novel features: 7/7 survived (overdose, nndss, values, places, fresh, covid, datasets with-column).
- Remaining WARN: 2 generator-emitted dead helpers (hasChangedLocalFlags, requiredInputWaived) in generated helpers.go; not shipping-scope behavior.
- Behavioral spot checks run live 2026-12-05: overdose --state OH (OH 2026-06 2312 deaths, -14.5% YoY), overdose ranking (all states), nndss --disease measles (U.S. Residents week 47), values xkb8-kh2a --column indicator, places --county King --state WA, fresh --since 3d --data-only, covid --state Washington, sync + datasets with-column mmwr_week.

Verdict: ship

## Post-review loop (phases 14-17 fixes)
- Applied 2 doc errors + 9 code-review fixes (see phase-4.95 findings). Regenerated docs from corrected research.json; hand-written command files preserved byte-identical.
- A regenerate under load average ~200 timed out its go test gate and recorded validate_gate_failure in .printing-press.json, which held the scorecard leg. A clean regenerate cleared it.
- Final shipcheck: 7/7 legs PASS, scorecard 95/100 Grade A, Sample Output Probe 7/7.
