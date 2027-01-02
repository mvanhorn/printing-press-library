# chembl-pp-cli shipcheck

## Run 1 (HOLD)
- verify PASS, validate-narrative PASS, dogfood PASS, workflow-verify PASS, apify-audit PASS, verify-skill PASS
- scorecard HOLD: 92/100 Grade A but `validate gate failed: chembl-pp-cli doctor` (a regenerate was interrupted mid-validate and recorded the failure) and live sample probe 1/5: four composite commands exceeded the 10s probe while ChEMBL answered in 2-7s per call.

## Fixes
- health_check_path moved from /status (slow aggregate) to /chembl_release/1; clean regenerate cleared the gate.
- Composite commands now fan out concurrently (molecule profile sections, lookup resolve exact matches, drug for-indication enrichment); target ligands scans potency-ordered activity pages sized to --limit and stops once enough distinct molecules are found.

## Run 2 (PASS)
- All 7 legs PASS. Scorecard 94/100 Grade A. Live sample probe 5/5 (1 skipped). verify PASS.
- Every novel command sampled live: molecule profile CHEMBL25, molecule targets CHEMBL941, target ligands CHEMBL203, lookup resolve imatinib/P00533, target drugs CHEMBL203, drug for-indication hypertension, molecule druglike CHEMBL25 CHEMBL1487 all returned correct, non-empty data.

## Verdict: ship

## Run 3 (after phase 14-17 review fixes)

Source changed after run 2 (output-review and code-review autofixes, doc corrections), so shipcheck was rerun. Verdict: PASS 7/7 legs, scorecard 94/100 Grade A, live sample probe 5/5. Proof: shipcheck-run3.txt. Final recommendation stays: ship.
