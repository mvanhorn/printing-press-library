# Phase 4.95 local code review: asin-pp-cli

Review path: direct subagent dispatch (one combined correctness/security/maintainability reviewer per round, read-only, local mocks only).

Autofix summary: 12 findings autofixed in place across 2 rounds (round 1: 8 findings; round 2: 4 leftovers). No commits (the working tree is not a repository); the build log lists the changes.

Convergence: findings cleared at round 3 (round-2 leftovers fixed: --target-rule on ids missing locally reads GET /products/{id}; bulk runs also stop on 401/403; notes count not-attempted items; paused_by_team PATCHes are skipped, not failed). Shipcheck after the fixes: 7/7, 96/100.

Deferred (low): `drops` still prints the generated "local store has not been synced yet" hint after `products list` filled the store through the recording transport; marking sync state from one list page could be wrong for long watchlists, so the hint stays.

Template-shape retro candidates:
- internal/store/store.go mergeKeepRicherValue (generated): keeps the old value when the API sends null. Wrong for APIs that return the whole object where null is meaningful. Worked around with store.ReplaceProduct in extras.go.
- Generated pp:happy-args reuse the spec's example ids for get/update/delete/check commands, so a live happy path targets a product that does not exist. Removed from products get.
- Generated sync-state hint ignores stores filled by a client hook.

Out-of-scope retro candidates: none.

/simplify was not run: the working copy is not a git repository, so there is no diff to scope it to.
