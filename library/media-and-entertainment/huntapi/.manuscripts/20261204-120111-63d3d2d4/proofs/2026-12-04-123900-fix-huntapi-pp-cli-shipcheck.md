# huntapi-pp-cli shipcheck (Phase 4)

Command: `cli-printing-press shipcheck --dir $CLI_WORK_DIR --spec <huntapi.json> --research-dir $API_RUN_DIR --no-live-check`
(live sampling is left to the user-run live dogfood: the agent has no API key.)

## Runs

| Run | verify | validate-narrative | dogfood | workflow-verify | apify-audit | verify-skill | scorecard | Verdict |
|---|---|---|---|---|---|---|---|---|
| 1 | PASS 100% (38/38) | FAIL | FAIL | PASS | PASS | FAIL | 88/100 A | FAIL (3/7) |
| 2 | PASS 100% (38/38) | FAIL | PASS | PASS | PASS | PASS | PASS | FAIL (1/7) |
| 3 | PASS 100% (38/38) | PASS (10 narrative commands, full examples) | PASS | PASS (no workflow manifest) | PASS | PASS | 89/100 A | PASS (7/7) |

Full outputs: `proofs/shipcheck-run1.txt`, `shipcheck-run2.txt`, `shipcheck-run3.txt`.

## Blockers found and fixes

1. verify-skill and validate-narrative: `download --max-duration` "declared elsewhere but not on download". The flags were declared in a shared helper; the static check reads the constructor. Declarations moved inline into `download` and `batch`.
2. dogfood dead flag `maxAge`: now honored by `spend --no-live`, which warns when the balance snapshot is older than `--max-age`.
3. dogfood dead function `retainCLIQueryParams` (and its only callee `retainExplicitQueryParams`) in generated `helpers.go`: no paginated endpoint uses them; removed.
4. dogfood novel hosts: `youtu.be`, `twitter.com`, `x.com` added to `documented-urls.txt` (YouTube short links and X are platforms HuntAPI documents); `youtube-nocookie.com` and `mobile.twitter.com` handling dropped from URL canonicalization.
5. validate-narrative run 2: the staged binary in `build/stage/bin/` predated the fixes; rebuilt.

## Scores

- verify pass rate: 100% before, 100% after.
- scorecard: 88/100 before, 89/100 after (Grade A). Lowest dimensions: Cache Freshness 3/10 (no sync resources by design), Dead Code 4/5, Type Fidelity 5/5.

## Behavioral check

Every novel command was run against an in-memory HuntAPI in `internal/cli/huntapi_novel_test.go`: download (submit, wait, save, sha256, reuse through a youtu.be link without a second submit), preflight (keep/drop reasons, cache hit, --out), batch (stops at --max-credits), reconcile (finishes a --no-wait job, refuses --retry-failed without a cap), history, manifest CSV, spend (groups, live balance). No wrong or empty output. Real-API behavior is checked in the live dogfood (Phase 18).

## Recommendation

ship (pending the Phase 18 live matrix, run by the user with their key).
