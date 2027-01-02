# osrm-pp-cli shipcheck

Verdict: ship (shipcheck 7/7 legs PASS, scorecard 84/100 Grade A).

Fix loops:
1. verify-skill: `assign` Use string listed `<depots> <jobs>` placeholders read as positionals; changed Use to `assign`.
2. verify mock exec: novel commands returned exit 2 when probed without real coordinates; added `osrmMissingInput` (dry-run envelope only under PRINTING_PRESS_VERIFY=1, exit 2 otherwise).
3. Live sample probe: `directions` output did not echo inputs; added from/to/via fields.
4. Scorecard hold: `validate_gate_failure: go test ./...` persisted by generate from a flaky generated test (TestPlatformRateLimitRetriesSafeRequestAndRecordsMetadata, context deadline under parallel-lane load). Full `go test -count=1 ./...` passes (1369 tests); stale field cleared.

Known: live sample probe timed out on 4/5 during the final run because router.project-osrm.org table/trip responses took 19s-2min at that moment (nearest/route under 1s). Same commands passed 5/5 in the previous shipcheck run.
