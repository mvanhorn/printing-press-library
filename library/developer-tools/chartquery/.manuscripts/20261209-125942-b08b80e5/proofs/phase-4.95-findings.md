# Phase 4.95 local code review: chartquery-pp-cli

**Autofix summary.** 17 findings were fixed in place over 2 rounds. The tree has no git repo, so there are no commits; the record is `proofs/phase-4.95-autofix.diff` (unified diff against the pre-review snapshot, 477 lines). It covers batch.go, build.go, chartquery_core.go, chartquery_util.go, label_lint.go, plot.go, refill.go, shares.go and chartquery_test.go (new `TestReviewFixes` and `TestWriteBlobConcurrentSameContent`). `internal/store/chartquery_migrations.go` had no findings.

Checked and clean, no change needed:
- **Credit table:** matches the `**Credit cost:**` lines in `research/chartquery-spec.json` for all 11 billable paths. usage, stats, jobs, render and view are free.
- **refill and the API key:** refill sends its raw GET on `c.HTTPClient`. The generated client sets `x-api-key` per request in `client.do` (client.go:1337), not in the transport, so no key goes out. The existing test asserts this.
- **The key in local data and output:** the key never reaches the ledger, cq_renders, cq_shares, stdout, errors or dry-run output. The ledger stores the URL path only, and `request_json` is the body only.
- **SQL:** every query is parameterized. The `spend --by` column comes from a fixed whitelist.
- **Store access:** no transactions and no Upsert. Every result set is fully read before any write. Scans use COALESCE or NOT NULL columns.
- **verify-friendly commands:** no `cobra.MinimumNArgs` and no `MarkFlagRequired`. `usageErr` gives exit 2. `dryRunOK` comes before any IO in every command except `build`'s planned dry-run (see the note below).
- **Timeout boundary:** passes. No hand-written file imports a sibling package that makes live requests. Every call goes through `flags.newClient()`, the generated client, or its `HTTPClient`, which has a whole-call Timeout.
- **pp:data-source:** shares is local and spend is auto. build, refill, label lint, wait, request and batch are live. All match what the commands do. plot was wrong and is fixed (see the list below).

What the fixes were, by category (not every finding is listed):
- **NaN/Inf input:** NaN or Inf values from CSV cells, `--data` or `refill --data` used to give a body that cannot be marshalled.
- **Parallel blob writes:** two workers writing the same blob shared one `.tmp` file and raced on rename.
- **Unreported spend:**
  - **build:** paid renders whose output write failed were missing from the credit totals.
  - **batch:** same problem, plus a 2xx JSON answer was billed and not counted.
- **batch share/is_async bodies:** these get a billed JSON answer and no image. They are now refused with exit 2 before any call.
- **build input checks:**
  - Two sources that map to one output file (`a.mmd` and `a.mermaid`) are now reported as failed, not rendered twice.
  - One file with an unknown extension and no `--engine` is now exit 2 instead of a call with an empty engine.
  - `--source` given together with a folder argument is now exit 2.
  - `rows.Err()` is now checked when reading the build state.
- **label lint exit codes:** an API error on a file counted as invalid printer code (exit 6). It is now `failed`, exit 5, with a `failed` count in the report and in help.
- **refill latest:** it now skips stored share ids that do not match the id pattern. The id ends up in the URL and in the default output name.
- **shares --markdown:** the iframe `src` used Go `%q` quoting. It is now HTML-escaped.
- **plot `pp:data-source`:** changed from live to auto. plot has a `--data-source local` mode and sets `flags.dataSource`, and only `auto` lets `--agent` meta report `local`.
- **Table output:** column width was counted in bytes and padding in runes.

## Template-shape retro candidates

These are in generated files and were not patched.

1. **The renderer commands refuse `--json` when the answer is a share.**
   - **Where:** internal/cli/chart_create.go:199-200. The same block is in chart_ai.go:178, chart_render.go:122, diagram_create.go:121, diagram_ai.go:121, diagram_render.go:110, label_preview.go:172 and label_render.go:102, and without usageErr in promoted_qrcode.go:229 and promoted_barcode.go:197.
   - **Severity:** medium.
   - **Template:** the binary-response endpoint command template, after `handleBinaryResponseDelivery`.
   - **Why it is a bug:** with `share=true`, the answer is JSON (`application/json`). The command still refuses `--json/--select/--csv` with "binary response cannot be rendered as structured output", because the binary header is set unconditionally.
   - **Fix belongs in the generator:** when the unwrapped content type is JSON, treat the answer as structured.
   - **Why filed, not fixed:** the identical block in 10 generated files is template shape.
2. **Three dead helpers, and deleting them would orphan four more.**
   - **Where:** internal/cli/helpers.go:864 `paginatedGetWithResponsePath`, :882 `retainCLIQueryParams`, :3144 `compactFields`.
   - **Severity:** low.
   - **Template:** the helpers.go pagination and compaction block.
   - **Why it is a bug:** grep finds nothing that calls the 3 helpers, tests included. But they are the only callers of `retainExplicitQueryParams` (:903), `responsePathPaginatedClient` (:822), `applyResponsePath` (:2219) and `paginatedGet` (:924).
   - **Why not deleted:** deleting only the 3 permitted helpers would leave 4 new dead functions and make dogfood's dead-code WARN worse.
   - **Fix belongs in the generator:** the generator should not emit pagination helpers for a spec with no paginated endpoints. As things stand, the whole chain (7 functions) has to go together.
3. **No root `--data-source` flag without syncable resources.**
   - **Where:** internal/cli/root.go:63 declares `dataSource`, and internal/cli/helpers.go:2537 `declaredAgentSource` reads it. No flag is registered, because the spec has no syncable resources.
   - **Severity:** low.
   - **Template:** root.go flag registration.
   - **Why it is a bug:** novel `auto` commands have to declare a local flag and copy it into `flags.dataSource` (plot, spend do).
4. **`pp:happy-stdin` accepts only a JSON payload.**
   - **Where:** generator validation, reported by the generate/verify binary as "invalid stdin_json payload".
   - **Severity:** low.
   - **Why it is a bug:** text-source commands (build with mermaid source, label lint) must use an inline flag in `pp:happy-args` instead.
5. **dogfood and verify write into the CLI tree root.**
   - **Where:** dogfood and verify write `dogfood-results.json` and a `chartquery-pp-cli` binary there.
   - **Severity:** low.
   - **Template:** the press tooling, not the printed CLI.

The build log's earlier note "`chart render` has no `--data1` flag" is stale. chart_render.go:130 has `--data1`, so it was not filed.

## Out-of-scope retro candidates (internal/cliutil, internal/mcp/cobratree)

None found.

## Surface-to-user findings

None. No finding needed a scope, research or regeneration tradeoff.

Noted without a change: `build --dry-run` on an existing path walks the folder and reads sources and the build state (read-only) to list stale files and credits. This deliberately departs from "dryRunOK before any IO". The absorb manifest asks for this, and the build log records it. Under `PRINTING_PRESS_VERIFY` it opens no store, and a missing path falls back to the standard dry-run envelope.

## Convergence

Findings cleared at round 3:
- Round 1: 14 fixed.
- Round 2: 3 fixed (a dead build branch, refill's error message for unusable ids, iframe escaping).
- Round 3: none.

## Review path

In-session direct review with three personas each round: correctness, security, and maintainability/reliability. No subagents and no `/review`. Gates at the end:
- `gofmt -l .` is empty.
- `go build ./...`, `go vet ./...` and `go test -count=1 ./...` pass (1444 tests). `-race` on the plot/build/batch/review tests passes.
- `build/stage/bin/chartquery-pp-cli` and `chartquery-pp-mcp` were rebuilt.
