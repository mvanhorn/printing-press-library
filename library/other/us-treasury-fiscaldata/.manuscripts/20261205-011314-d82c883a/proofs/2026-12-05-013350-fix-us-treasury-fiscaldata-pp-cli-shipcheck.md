# Shipcheck: us-treasury-fiscaldata-pp-cli

- shipcheck umbrella: PASS 7/7 legs (verify, validate-narrative, dogfood, workflow-verify, apify-audit, verify-skill, scorecard), exit 0.
- Scorecard: 93/100, Grade A. Sample output probe 6/6 novel commands pass live.
- Novel features: 6 planned, 6 built; each run live 2026-12-05 with plausible values (see build log).
- Warnings accepted: 3 generator-emitted dead helpers (endpointPositionalArgs, hasChangedLocalFlags, requiredInputWaived); defaultSyncResources empty (no novel command reads the local store; all answer commands are live).
- Final ship recommendation: ship
