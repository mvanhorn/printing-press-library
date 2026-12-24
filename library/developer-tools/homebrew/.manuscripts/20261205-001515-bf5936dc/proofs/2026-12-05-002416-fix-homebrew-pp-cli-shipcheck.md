# homebrew-pp-cli shipcheck

Command: cli-printing-press shipcheck --dir <cli> --spec homebrew-openapi.yaml --research-dir <run>
Result: exit 0, 7/7 legs PASS (verify, validate-narrative, dogfood, workflow-verify, apify-audit, verify-skill, scorecard).
Scorecard: 87/100 Grade A (first loop; no before/after delta, no fixes needed).
Gaps: insight 4/10 (scorecard-only polish).
Sample output probe: not run; the sample harness refuses to copy a local store over 256 MiB (full catalog sync is ~390 MiB, mostly the generator's full-JSON FTS index). Every novel command was run by hand against the live API and the synced store during Phase 3 (outputs in the build log); the live dogfood matrix in Phase 18 covers them again.
Top blockers: none.
Final ship recommendation: ship
