Manifest transcendence rows: 3 planned, 3 built. Phase 3 will not pass until all 3 ship.

# yir-pp-cli build log

## Slice 1 - foundation (shared helpers)
- internal/cli/yir_jobs.go: type-to-path mapping (image, video, audio with generate_music / generate_sound_effect / generate_speech, 3d), --param / --params-json parsing, standard request body, max_cost rounding (ceil to 6 decimals), status long-poll loop (wait=30 under the 60s default request timeout), typed job outcome exit (5 on failed / cancelled), local ledger recording (resource_type "job", merges snapshot plus _local facts), result download to <job-id>-<n>.<ext> with a JSON sidecar (signed URLs fetched with the guarded plain client and no gateway key).
- go build / go vet green.

## Slice 2 - absorbed rows 8-10
- wait (row 8): yir-pp-cli wait <job-id> [--max-wait]. Read-only; records the job.
- upload (row 9): yir-pp-cli upload <path> [--media-type --idempotency-key --max-wait]. Multipart plan, PUT parts to signed URLs, complete, poll until ready. Default Idempotency-Key is a hash of name, type and content so reruns replay instead of creating a new file.
- download (row 10): yir-pp-cli download <job-id> [--out]. mcp:local-write.

## Slice 3 - transcendence rows 1-3
- shop (row 1): one POST /v1/quotes (via the read-only POST path so verify does not short-circuit it), ranked by expected_amount; unquoted and errored rows last with the error code.
- run (row 2): quote, submit with max_cost = quoted amount (or --max-cost), wait, download, record. Prints the Idempotency-Key on stderr; --idempotency-key resumes an interrupted run. Annotated pp:live-happy-path; refuses to submit when the quote has no amount and no --max-cost is given.
- ledger (row 3): reads resource_type "job" from the local store (drain-first ListScan, missing-store guard returns []), --since / --status / --model / --limit.

## Tests
- shop_test.go: ranking order, rank numbering, official comparison carry-over, error / no-supply rows, empty batch, model de-dup.
- run_test.go: max_cost rounding and pattern, param typing, type/operation resolution, request body, file extensions.
- ledger_test.go: record-merge-read round trip on a temp store, --since / --status / --model / --limit filters, empty ledger marshals as [].

## Doc and manifest alignment
- The generator promoted single-operation resources: balance and quotes are top-level commands. research.json, README.md, SKILL.md and the manifest now say `balance` and `quotes` (not `balance get` / `quotes quote-batch`), and generated row names were normalized to the real command paths.
- The ledger Long Description no longer points at an `analytics` command this CLI does not have.
- README.md / SKILL.md command reference gained a short "job helpers" entry for wait, upload, download.

## Deferred (operator decision at Gate 1.5)
- batch (resumable plan file) and rescue (re-run a failed ledger job on another model) are follow-ups, not stubs.

## Generator notes
- dogfood reports one dead generated helper (retainCLIQueryParams in helpers.go); it is generator-owned and left unchanged.
- Generated endpoint commands validate required inputs before --dry-run (exit 2 on a bare `images quote --dry-run`); verify uses pp:happy-args for those.
