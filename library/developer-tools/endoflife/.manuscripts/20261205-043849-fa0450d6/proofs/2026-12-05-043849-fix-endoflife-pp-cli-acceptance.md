# endoflife-pp-cli Phase 5 acceptance

Level: full live matrix (keyless API, no auth).
Result: PASS. 136/136 tests passed, 0 failed, 94 skipped (framework mutating/learn-loop commands and positional-fixture skips), coverage not hollow.
All 6 novel commands (stack check, upcoming, upgrade-path, compare, resolve, fresh) pass help, happy_path, json_fidelity and dry_run_json against the live API.

Fixes applied during Phase 5:
- pp:happy-args positional tokens rewritten to the `<name>=value` grammar so compare/resolve/upgrade-path/stack check get real fixtures (previous run was coverage_hollow for compare and resolve).
- compare Use line simplified to a single `<target>...` placeholder.
- Stale build/stage binary rebuilt before shipcheck (recipe with --fail-on had failed against the old binary).

Marker: phase5-acceptance.json status pass, minted after the final source edit.

## Re-run after Greptile round 1 (PR #2586)

Fixes: stack check --deliver now ships the report when --fail-on is met (threshold exit keeps code 1); behind_latest compares version order (newer-than-feed patches are not behind; unorderable versions report latest_mismatch); generated endpoint commands unwrap the {schema_version,total,result} envelope for table/CSV/plain output while --json keeps the full response.
Full live matrix re-run on the final source: PASS, 136/136, 0 failed, coverage not hollow. Marker re-minted and synced to the embedded and archived proofs.

## Re-run after Greptile round 2 (PR #2586)

Fixes: CSV/plain --select now applies envelope-rooted paths (result.name, total) to the original response before unwrapping, and row paths (name) to the unwrapped rows, matching --json; stack check compact/agent output keeps latest_mismatch.
Full live matrix re-run on the final source: PASS, 136/136, 0 failed, coverage not hollow. Marker re-minted and synced to the embedded and archived proofs.

## Re-run after Greptile round 3 (PR #2586)

Fix: after an envelope-rooted --select runs, --compact no longer strips the requested columns (tags tags --csv --compact --select result.name,result.uri keeps uri).
Full live matrix re-run on the final source: PASS, 136/136, 0 failed, coverage not hollow. Marker re-minted and synced to the embedded and archived proofs.
