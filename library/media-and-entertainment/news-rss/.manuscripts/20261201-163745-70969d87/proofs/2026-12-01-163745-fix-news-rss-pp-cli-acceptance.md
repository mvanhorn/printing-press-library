# Acceptance Report: news-rss

- Level: Full Dogfood (`cli-printing-press dogfood --live --level full`)
- Tests: 194/194 passed (0 failed, 0 hollow features, 7/7 novel features live-verified)
- Auth context: `none` (all 3 sources public keyless XML feeds)
- Gate: PASS

## Fixes Applied Inline During Phase 5
1. CLI fix: Added markerless `internal/cli/xml_endpoints.go` so raw RSS/Atom spec endpoints (`aggregators mediagazer`, `aggregators memeorandum`, `google top`, `google search`, `google topic`, `bing`) parse live XML into structured JSON/tables instead of failing on JSON content-type checks.
2. CLI fix: Added bounded HTTP 429 retries (`MaxRetries: 2`) inside `internal/source/rss/client.go` while still calling `limiter.OnRateLimit()` and propagating `*cliutil.RateLimitError` when retries are exhausted.
3. CLI fix: Detected Google News `"This feed is not available."` sentinel on invalid geo locations (`internal/cli/geo_cmd.go`) and returned typed exit code 3 (`notFoundErr`).
4. CLI fix: Returned exit code 3 (`notFoundErr`) when `read` is given a nonexistent explicit article ID while preserving exit-0 empty-store handling for `read latest`.
5. CLI fix: Enforced 2+ queries on `sweep` (`internal/cli/sweep.go`), returning exit code 2 (`usageErr`) for single-argument error probes.
6. CLI fix: Annotated `watch run` with `pp:preview-happy-path` (`--no-mark-seen`) and `watch` aliases in `research.json`, eliminating hollow coverage (`hollow_features: []`).

## Printing Press Issues (for Retro)
- `internal/cli/helpers.go:686` (`retainCLIQueryParams`): generated helper unused on non-paginated internal YAML specs (1 dead helper warning in dogfood).
- Internal YAML specs returning XML feeds (`response_format: xml`) are rejected by default generated JSON endpoints unless overridden or declared XML.

## Acceptance Marker
- `<runstate>/cli-printing-press-db64fc73/runs/20261201-163745-70969d87/proofs/phase5-acceptance.json` (`status: "pass"`, `matrix_size: 194`, `tests_passed: 194`, `tests_failed: 0`, `hollow_features: []`)
