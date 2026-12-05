Manifest transcendence rows: 7 planned, 7 built. Absorbed hand-code rows 14-16 (wait, batch, request) built.

# piloterr-pp-cli build log

## Built (hand-written, internal/cli)
- piloterr_core.go: process-wide store, endpoint catalog lookup (command phrase, op name, API path, typed command via pp:path), request log with a recording RoundTripper (registerClientHook) for every GET /v2/* and /v1/jobs/* call, store-backed reuse window (callPiloterr), error helpers, job polling, spend summaries.
- piloterr_catalog.go: all 390 GET endpoints of the full Piloterr document with per-call credits parsed from each "Credit cost" line (-1 when unpriced: the finder lookups).
- piloterr_util.go: --since / --reuse parsing, emitResult, toRow, workCtx.
- internal/store/extras.go: piloterr_requests, piloterr_serp_snapshots, piloterr_price_snapshots, piloterr_companies.
- Transcendence: fetch (crawler -> rendering -> webunlocker ladder, challenge skips rendering, --probe antibot, --reuse), enrich (6 sources, 3 in flight, partial failures with fetch_failures, profile saved), cost (catalog price x inputs, workflow ranges, --from minus stored answers, --balance from free usage), serp track (snapshot + diff new/up/down/same/dropped, --domain best rank), serp pages (search + top N through the ladder), price track (Amazon/Walmart/eBay snapshot + diff, --offers, --history), history (log list, --credits per endpoint and day, history show <id|latest> replay).
- Absorbed: wait (job polling, typed exit codes), request (any of the 390 GET endpoints, required-param check, price on stderr, --async --wait), batch (bounded concurrency, --max-credits refuse/stop, rerun only pays for unfinished inputs, fatal error stops).
- Tests: piloterr_novel_test.go (20 tests: catalog lookup, credits, request key, secret stripping, HTML verdicts, price parsing, SERP diff, retailer detection, snapshots, merge priority, params, store round trips, jobs).

## Hand edits to generated files
- helpers.go classifyAPIErrorOnly: Piloterr's 401 "Rate limit exceeded" maps to exit 7 (not auth), 402 to exit 5 with an out-of-credits hint.
- linkedin_company-info.go, crunchbase_company-info.go: optional `query` param wired by hand as --query (the generator dropped it as a "filtered global query param"); one of --query/--domain required; Short/Example/flag text rewritten (generator truncated them at a backtick).
- 43 endpoint files: is_async/soft_fail flag descriptions de-backticked (pflag showed `202` and `error` as the flag type).

## Deliberately deferred
- No screenshot path in request/batch (binary answer; the typed `website screenshot` command covers it).
- Async 202 calls are counted at the endpoint price when submitted (the API does not say when a job is billed).

## Generator limitations found (retro)
- Optional `query` param dropped on endpoints where it is not required (linkedin/crunchbase company-info).
- Short/flag descriptions truncated at the first backtick-dot sequence; backticked words become pflag type names.
- Generated `company-info` commands carry an odd `list` alias.
- Novel-feature example hosts must appear in research artifacts (needed documented-urls.txt).
- A local `--max-age` flag would shadow the global `--max-age`; renamed ours to --reuse.
