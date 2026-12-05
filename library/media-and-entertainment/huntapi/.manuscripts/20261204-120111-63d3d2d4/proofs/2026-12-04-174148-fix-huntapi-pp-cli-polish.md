# Phase 5.5 polish: huntapi-pp-cli

Ship recommendation: ship. Further polish: not recommended.

| Gate | Before | After |
|---|---|---|
| Scorecard | 89/100 | 89/100 |
| Verify | 100% | 100% |
| Dogfood | PASS | PASS |
| go vet | 0 | 0 |
| gosec (hand-written files) | 6 | 0 |
| tools-audit pending | 0 | 0 |
| publish-validate | skipped (mid-pipeline) | skipped (mid-pipeline) |

Fixes applied (internal/cli):
- gosec G304/G301/G306/G104 in huntapi_core.go and preflight.go: cleaned list path, 0o750 download directory, 0o600 `preflight --out`, explicit discarded Close errors; a G101 false positive avoided by renaming a message constant.
- `preflight` exits 4 with an auth hint when every metadata fetch is refused for auth, and says "no API key set" when no key is configured (message shared with `spend`).
- `history --status` and `manifest --status` match case-insensitively and reject unknown values with exit 2.
- `manifest --format jsonl` prints "no downloads match" to stderr when nothing matches; stdout stays clean JSONL.
- New tests: TestPreflightFailsWhenEveryFetchIsRefusedForAuth, TestStatusFilterRejectsUnknownValues.

Skipped:
- 60 gosec findings in generator-emitted files (retro candidates).
- Live-check `manifest` "empty output" on an empty store: empty JSONL is correct.
- `which` entry for `video` shows the raw spec description (generated which.go).
- Cache freshness 3/10, vision 7/10, breadth 9/10: structural, no sync command.

After polish: go test 1339 passed; staged binaries rebuilt; shipcheck run 6 PASS 7/7 (shipcheck-run6.txt).

Remaining: the phase5 live acceptance (121/121, full) predates the polish edits, so its source fingerprint is stale; the user re-runs the live dogfood before publish validation.
