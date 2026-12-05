### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Media metadata (free, file size + full metadata) | huntapi-mcp media_metadata; @huntapi/cli media-metadata; SDK mediaMetadata | (generated endpoint) media metadata | --select/--fields projection, --json/--agent, typed exit codes, cached in local store |
| 2 | Video download (GET/POST, quality, format, download_type, max_duration, webhooks) | huntapi-mcp video_download; SDKs; @huntapi/cli video-download | (generated endpoint) video download | --dry-run, flags named after API params, job recorded locally |
| 3 | Audio download (format, quality, max_duration, webhooks) | huntapi-mcp audio_download; SDKs | (generated endpoint) audio download | same as video, job recorded locally |
| 4 | Job status poll | huntapi-mcp jobs; SDK jobs | (generated endpoint) jobs get | job row upserted into local store |
| 5 | Wait for job until terminal (CompletedJob/Error/NotFound/BadRequest), backoff 1.5x up to 60s, timeout | huntapi-python/node wait_for_job | huntapi-pp-cli jobs wait | progress bar on stderr, --timeout, exit code per terminal status |
| 6 | Usage / credits | huntapi-mcp usage; SDK usage | (generated endpoint) usage get | --select credits/packs |
| 7 | Engine/path health stats | huntapi-mcp stats; SDK stats | (generated endpoint) stats get | 403 explained as per-account feature gate |
| 8 | Concurrent batch helper (thread pool, per-item results) | huntapi-python/node batch() | (behavior in huntapi-pp-cli batch) bounded --concurrency, per-item result lines | resumable, dedup, credit guard |
| 9 | Retries on 408/429/5xx with Retry-After | SDKs | (behavior in huntapi-pp-cli media metadata) generated client retry/backoff | shared by all commands |
| 10 | Shared params fields / is_async / soft_fail | spec components | (behavior in huntapi-pp-cli media metadata) --fields, --is-async, --soft-fail flags | consistent across endpoints |
| 11 | Raw request to any path | @huntapi/cli request | (behavior in huntapi-pp-cli api) generated api passthrough | auth injected, JSON output |
