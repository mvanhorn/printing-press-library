# YNAB polish (reprint)

Ship recommendation: ship. Scorecard 88 to 88, verify 100 to 100, gosec 1 to 0, tools-audit 0 to 0.

Fixes:
- Default plan file follows --home, YNAB_HOME and YNAB_CONFIG_DIR, with a test
- pp:data-source: live on the six hand-written commands, with a test
- Fixed --select examples in README, SKILL and research.json
- Removed references to nonexistent commands; corrected the local-storage description
- Milliunit guidance on two transaction tool descriptions
- Reworded help summaries for accounts reconcile and export
- Annotated one gosec false positive in ynab_plan.go

Skipped: findings in generated files (retro candidates); output review and live-check sampling not run.
Open: accounts reconcile field local_cleared_total holds YNAB's cleared balance.

Live test and both proofs were rerun on the changed tree after polish.
