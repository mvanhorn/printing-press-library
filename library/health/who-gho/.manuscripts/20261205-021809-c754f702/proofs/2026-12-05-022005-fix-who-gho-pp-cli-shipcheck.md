# who-gho-pp-cli shipcheck

Loop 1: FAIL (6/7). validate-narrative ran the stale staged scaffold binary (unknown flag --top, facts missing); verify mock EXEC failed on benchmark when the country had no rows (returned error).
Fixes: rebuilt build/stage/bin; benchmark now returns an exit-0 result with a note and null value when the country has no data.
Loop 2: PASS (7/7 legs): verify PASS, validate-narrative PASS, dogfood PASS (WARN: 3 dead generated helpers), workflow-verify workflow-pass, apify-audit PASS, verify-skill PASS, scorecard 95/100 Grade A.
Live sample probe: 7/7 novel commands passed.
Verify pass rate: benchmark EXEC 2/3 -> 3/3. Scorecard 95 -> 95.
Behavioral spot checks (live): rank WHOSIS_000001 --region EUR top = CHE 83.8 (2023); compare USA/GBR/JPN 2018-2023; country KEN 4 indicators; benchmark BRA vs AMR/GLOBAL/WB groups; describe MDG_0000000007 --country IND; sex-gap AFR; movers MDG_0000000007 2000-2020 (RWA -142.58).
Verdict: ship
