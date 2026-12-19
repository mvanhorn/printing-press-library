# Phase 4.95 findings: hand-written code and docs review

Run 20261208-184103-dda285db. Two independent reviewers read the shipped tree: one for SKILL/README/AGENTS semantics and correctness (phases 14 and 15), one for the hand-written Go commands (phase 17). The phase 14 receipt was recorded as completed before its reviewer returned; its findings are handled here.

Status: PASS after fixes.

## Fixed

- Docs (error): `run`, `shop` and `upload` skipped input validation under a user's `--dry-run`. `run` and `shop` now validate every input and print the planned requests; validation failures exit 2 with `success:false`.
- Docs (error): README config path said `~/.config/yir-standard-async-pp-cli/`; now `~/.config/yir-pp-cli/`.
- Docs: `auth-status` -> `auth status`; "run the list command" -> `models list`; shop example used a non-canonical Veo ID; shop wording now says the official price appears where the catalog has one; wait exit 5 now mentions the --max-wait timeout; ledger `--agent` keeps `billing_status`; a video-from-uploaded-frame recipe was added and checked with a free live quote.
- Code: default `max_cost` equalled the quote, which the gateway contract says skips every pricier fallback route. `run` now adds `--headroom` (default 25%) and documents it.
- Code: after a job exists, wait or download failures still print `job_id`, `status` and `idempotency_key` on stdout, so a caller waits or downloads instead of paying again.
- Code: the stderr resume hint now carries both `--idempotency-key` and `--max-cost`, so a resumed submit matches the original body.
- Code: a 409 on a billable submit (`run`, `upload`) is never turned into a successful no-op by `--idempotent`.
- Code: status long-poll `wait` is bounded by the client `--timeout`; a zero-wait round pauses 2s instead of sleeping the whole remaining window.
- Code: expired results and expired upload plans get specific messages; verify mode caps waiting at 5s.

## Left as known limitations

- `which` ranks generated `models*` commands above `shop` for price queries because command-name tokens outweigh description matches (generator ranking).
- Generator boilerplate in SKILL/README (learning-loop examples, `--deliver` list, cookie storage line) matches other published CLIs and was not hand-edited.
- `job get` / `job cancel` one-line summaries come from the OpenAPI description text.
- No unit tests for the network paths of `yirWaitJob`, `yirPutParts` and `yirFetchToFile`; they were exercised live (wait, download) and by review.
