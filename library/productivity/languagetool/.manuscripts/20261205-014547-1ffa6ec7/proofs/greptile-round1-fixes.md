# Greptile round 1 fixes: languagetool-pp-cli

| # | Finding | Fix | Regression test |
|---|---------|-----|-----------------|
| 1 | MCP `check_create` sent JSON to the form-only /check | `check_create` now uses `ltCheckFormHandler`, the same form-encoded client the CLI uses, with the same TLS, headers and free-tier pacing | `TestCheckCreateSendsFormEncodedBody`, `TestCheckCreateRequiresTextOrData` (internal/mcp/lt_check_test.go) |
| 2 | Prose was persisted despite `LANGUAGETOOL_NO_LOCAL_DATA=1` | With the opt-out set, `check`, `fix` and `changed` open no store and save no run; `baseline save`/`diff` and `words add`/`remove` refuse with exit 2; and the generated learn/playbook store seed is skipped. History never stores whole sentences, only flagged text, rule, message and position. | `TestNoLocalDataPersistsNothing`, `TestRunDoesNotPersistSentences` |
| 3 | Baselines were keyed by relative path in a user-wide DB | Baseline keys are now absolute, symlink-resolved paths, and fingerprints are computed on that key in a new `lt_baseline_v2` table | `TestBaselineKeyIsAbsolutePerCheckout`, `TestHistoryRoundTrip` (two checkouts) |
| 4 | `baseline diff` accepted every occurrence of a saved fingerprint | Occurrence counts are stored, and `DiffBaseline` consumes one saved occurrence per match | `TestDiffBaselineCountsOccurrences`; live: a duplicated sentence is reported as 2 new / 2 still present, exit 1 with `--fail-on-new` |
| 5 | The byte-per-minute limit was not enforced | A sliding 60-second `ByteWindow` caps request bodies at 75,000 bytes on api.languagetool.org, alongside the 20 req/min limiter (CLI and MCP) | `TestByteWindowLimitsBytesPerMinute` |
| 6 | `changed` read the wrong paths when `diff.relative=true` | git diff now runs with `--no-relative`, so paths resolve against `--show-toplevel` | `TestChangedDiffArgsIgnoreDiffRelative` (real git repo with diff.relative=true) |
| 7 | A clean `changed` run left `report` showing stale findings | An empty run is saved when no changed prose files exist | `TestChangedCleanDiffRecordsEmptyRun` |
| 8 | Fence regex closed on any ``` or ~~~ | `FencedCodeSpans` follows CommonMark: a block closes only on the same fence character with at least the opening length, and an unclosed block runs to EOF | `TestFencedCodeSpansCommonMark` |

After the fixes:
- go test: 1396 passed.
- shipcheck: 7/7 PASS, scorecard 93/100.
- Full live dogfood: 144/144 PASS, no hollow features, and phase5-acceptance.json re-minted.
