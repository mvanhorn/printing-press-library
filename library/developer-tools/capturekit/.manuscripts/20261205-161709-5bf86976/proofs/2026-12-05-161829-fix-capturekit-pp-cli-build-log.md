Manifest transcendence rows: 8 planned, 8 built. Phase 3 will not pass until all 8 ship.

## Slice 1: foundation (P0)
- internal/store/extras.go: ck_requests (ledger of billable calls), ck_captures (capture rows keyed by canonical options hash; bytes in a blob folder beside the DB), ck_documents (content/analyze answers per URL), ck_changes (visual and content changes).
- internal/cli/capturekit_core.go: process store, ledger, recording transport via registerClientHook (logs every billable call from typed commands, novel commands and MCP tools; files captures and documents; async job results become documents), S3 credentials from CAPTUREKIT_S3_SECRET_KEY / CAPTUREKIT_S3_ACCESS_KEY_ID or stashed flags added on the wire only (never in params, dry-run, errors or ledger), Accept */* on capture, jobs, usage.
- internal/cli/capturekit_media.go: canonical capture options and hash, blobs, document fields, file naming, pixel diff (PNG/JPEG, hash-only for WebP/PDF), link set diff.
- internal/cli/capturekit_util.go: duration/since parsing, URL inputs (args, --file, stdin), output helpers.
- No sync/search: the API has no list endpoints, so the store is filled by the transport.

## Slice 2: absorbed (P1)
- wait <job-id>: polls /v1/jobs/{id} (free) with backoff, typed exit codes; finished content/analyze jobs are filed as documents.
- request <path>: GET or POST any path, --param, --body JSON/@file, binary to --output or a non-TTY stdout.
- batch <capture|content|analyze>: URLs from args/--file/stdin, --param for every call, --concurrency, --max-credits estimate + stop, reuse of identical local captures/answers (--reuse-within), resume from <dir>/manifest.json, fatal 401/402/429 stops the run.
- Generated endpoint commands (capture, content, analyze, website, usage, stats, capturekit-jobs) cover rows 1-7; rows 10, 11 and 13 are generated behavior (shared flags, client retry, which).
- P1 review gate: content/batch/request --help, --dry-run, --json all clean; S3 secret absent from capture --dry-run output.

## Slice 3: transcendence (P2), all 8 rows
- shot: canonical options hash, reuse within --reuse-within (copy from blob, 0 credits, ledger row reused=1), auto file naming, --data-source local reuse-only (exit 3 on miss), pp:live-happy-path.
- diff: options from flags or the URL's last capture, sha256 then pixel ratio (PNG/JPEG; WebP/PDF hash only), --threshold/--tolerance, --diff-out mask PNG, change event, --fail-on-change exit 6, --data-source local compares the last two captures.
- markdown: content include_markdown+use_defuddle, <dir>/<host>/<path>.md with YAML front matter (url, title, description, fetched_at, source, content_sha256), unchanged files not rewritten, --force, pp:live-happy-path.
- page-diff: metadata fields and internal/external/social link sets vs the last stored content answer, baseline on first fetch, change event, local mode, --fail-on-change exit 6.
- matrix: devices and WxH viewports fan-out (concurrency), <dir>/<host>/<date>/ files + manifest.json, reuse of identical captures, pp:live-happy-path.
- leads: newest analyze answer per URL flattened to one row per distinct email/phone (lowercase emails, digit phones) with every domain seen, --domain/--since/--kind/--limit, --missing lists hosts with no analysis.
- history: UNION timeline of captures, content/analyze documents, changes and crawler calls per URL or host (subdomains), --kind/--since/--grep, --older-than lists URLs due for refresh.
- spend: ledger grouped by endpoint/day/domain/command since --since, live /v1/usage balance + burn rate + days left + lasts_until_renewal; --data-source local skips usage.

## Decisions
- No `search` command exists (no sync surface); leads/history Long descriptions now point at each other and spend instead (manifest, brainstorm and research.json updated to match).
- The generated write-through cache is switched off while typed capture/website run: it cannot key a base64 image or HTML and printed "items returned but not cached locally" on every capture. The CLI's own recorder files captures (blob + ck_captures) and the ledger.
- capture's generated Accept: application/pdf is replaced by */* on the wire.
- Exit 6 is the diff/page-diff --fail-on-change code (declared in pp:typed-exit-codes).

## Tests
- capturekit_logic_test.go: URL canonicalization, options hash, file naming, pixel diff (identical, 30% stripe, size change, PDF), page doc drift (and no drift), leads dedupe (newest analysis per URL, kind filter, empty), markdown front matter round trip, runway projection, secret redaction, S3 wire injection.
- capturekit_http_test.go (httptest mock API): shot reuse and device miss and local exit 3; diff baseline/sha/pixels/--fail-on-change exit 6/--diff-out/local; page-diff baseline/no-change/drift + typed content recorded + history grep + empty []; batch analyze resume, leads dedupe, --missing, spend live/local; markdown unchanged skip; matrix 3 variants + reuse; capture S3 flag secret on the wire only, never in the ledger.

## Deferred
- None of the approved rows. Generator note for retro: write-through cache warns on binary GET answers (capture) instead of skipping them.

## Phase 3 Completion Gate
- Per-row --help: diff, shot, markdown, page-diff, matrix, leads, history, spend, wait, batch, request, content, which all resolve as `<leaf> [flags]`.
- dogfood novel_features_check: planned 8, found 8, no missing, not skipped.
