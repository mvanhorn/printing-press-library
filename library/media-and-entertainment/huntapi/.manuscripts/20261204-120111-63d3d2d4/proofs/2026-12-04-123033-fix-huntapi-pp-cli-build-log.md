Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# huntapi-pp-cli build log (Phase 3)

## Built

Priority 0 (data layer)
- `internal/store/extras.go`: tables `hunt_jobs` (indexed on canonical_url, status), `hunt_metadata`, `hunt_usage_snapshots`.
- `internal/cli/huntapi_store.go`: merge upsert that never erases stored values, reusable-job lookup, filtered listing, metadata cache, usage snapshots.
- `internal/cli/huntapi_core.go`: canonical media URL (youtu.be, shorts, live, embed and watch?v= map to one key; utm_*, si, feature, igsh, fbclid... dropped; twitter.com becomes x.com), submit, job parse, wait with 1.5x backoff to 60s, streaming file save with sha256, and a client hook that records every download submit, job poll, metadata read and usage read made by any command (generated `video`, `audio`, `huntapi-jobs`, `media`, `usage` included). The hook is off under verify, dry-run and when local data is disabled.

Priority 1 (absorbed)
- Rows 1-4, 6, 7: generated endpoints `media`, `video`, `audio`, `huntapi-jobs`, `usage`, `stats`.
- Row 5: `wait <job-id>` (progress on stderr, --interval, --wait-timeout, --save, exit 0/2/3/5 per final status).
- Row 8: `batch <file|->` (bounded --concurrency, dedup, reuse of completed and in-flight jobs, credit budget = min(--max-credits, live balance)).
- Rows 9-10: generated client retries and `--fields`, `--is-async`, `--soft-fail` on `media`.
- Review gate: `wait`, `batch`, `media` pass --help examples, --dry-run --json envelopes; `history --json` returns `[]` on an empty store.

Priority 2 (transcendence), all 6 rows
1. `download <url>`: submit, wait, save; reuses a prior job for the same canonical URL (`--force` to pay again); --no-wait, --max-duration, --quality, --format, --download-type, --wait-timeout. Annotated `pp:live-happy-path` with the cheapest args (`--audio --max-duration=30`, 1 credit).
2. `preflight <file|->`: free metadata (cached 7 days, `--refresh`), drops unavailable (API 4xx), too long, too big, already downloaded; transport failures go to `fetch_failures`; verdict against the live balance; `--out` writes kept URLs.
3. `history`: local, filters --status (API or friendly names), --since, --url, --endpoint, --limit.
4. `reconcile`: re-polls unfinished jobs, `--save` for finished jobs without a file, `--retry-failed` requires `--max-credits` and is capped by the live balance; skips URLs that later completed.
5. `spend`: groups by day, week, endpoint, extractor; burn per day, runway, days to renewal, drift between the API usage counter and local jobs (needs two snapshots).
6. `manifest`: json, jsonl or csv; joins jobs with cached metadata; `--saved-only`.

## Tests

`internal/cli/huntapi_novel_test.go` runs every novel command against an in-memory HuntAPI (httptest): canonical URL table, flag parsers, download then reuse through a youtu.be link (one submit only), saved file content and sha256, history, manifest CSV, spend by endpoint with a live balance, preflight keep/drop reasons plus cache hit, batch stopping at --max-credits 1, reconcile finishing a --no-wait job and refusing --retry-failed without a cap, empty-store `[]` output. Full suite: 1331 tests pass; go vet clean.

## Decisions

- `jobs` is a reserved framework name, so the generated job resource is `huntapi-jobs`; novel commands are top-level `history`, `reconcile`, `wait`.
- Absorbed rows 9-10 named `media metadata`; the generator promoted the single-endpoint resource to `media`. The manifest rows were normalized to `(behavior in huntapi-pp-cli media)`; same command, no scope change.
- Root `--timeout` (60s default) is per request. Long work (`download`, `wait`, `batch`, `reconcile`, `preflight`) is bounded by `--wait-timeout`, and by `--timeout` only when the user sets it.
- Under dogfood: waits are capped at 25s (a still-running job exits 0 with a resume hint), batch handles 2 URLs, preflight 5, reconcile 5.
- Under verify the POST short-circuit is detected and reported as `NotSubmitted`; file saves never dial the media host.
- Failed jobs are counted as spent in `spend` (upper bound): HuntAPI does not document whether a failed job refunds the credit.

## Deferred

- No `search` over titles: the framework `search` covers synced resources only, and this API has none. Help text for `history` points to it as the manifest wording required; revisit in polish.
- `stats` returns 403 unless enabled for the account; left as the generated command.

## Generator limitations found

- Single-endpoint resources are promoted to top-level commands, so manifest command paths written as `<resource> <operation>` do not resolve.
- `novel_host_check` only reads URLs from known research file names (`documented-urls.txt`), not from the brief.
