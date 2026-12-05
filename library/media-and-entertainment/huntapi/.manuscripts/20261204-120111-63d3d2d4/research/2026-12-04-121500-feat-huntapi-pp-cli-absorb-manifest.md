# HuntAPI absorb manifest

Sources: huntapi/huntapi-mcp (6 tools), huntapi/huntapi-cli (Node, 6 commands + request), official SDKs (python/node/go/ruby/php/java/dotnet: endpoint methods, wait_for_job, batch), langchain-huntapi / crewai-huntapi tools (metadata + download). Competitors outside the brand: yt-dlp, cobalt (self-host only).

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Media metadata (free, file size + full metadata) | huntapi-mcp media_metadata; @huntapi/cli media-metadata; SDK mediaMetadata | (generated endpoint) media | --select/--fields projection, --json/--agent, typed exit codes, cached in local store |
| 2 | Video download (GET/POST, quality, format, download_type, max_duration, webhooks) | huntapi-mcp video_download; SDKs; @huntapi/cli video-download | (generated endpoint) video | --dry-run, flags named after API params, job recorded locally |
| 3 | Audio download (format, quality, max_duration, webhooks) | huntapi-mcp audio_download; SDKs | (generated endpoint) audio | same as video, job recorded locally |
| 4 | Job status poll | huntapi-mcp jobs; SDK jobs | (generated endpoint) huntapi-jobs | job row upserted into local store |
| 5 | Wait for job until terminal (CompletedJob/Error/NotFound/BadRequest), backoff 1.5x up to 60s, timeout | huntapi-python/node wait_for_job | huntapi-pp-cli wait | hand-code: progress on stderr, --timeout, --save DIR, exit code per terminal status |
| 6 | Usage / credits | huntapi-mcp usage; SDK usage | (generated endpoint) usage | --select credits/packs |
| 7 | Engine/path health stats | huntapi-mcp stats; SDK stats | (generated endpoint) stats | 403 explained as per-account feature gate |
| 8 | Concurrent batch helper (thread pool, per-item results) | huntapi-python/node batch() | huntapi-pp-cli batch | hand-code: bounded --concurrency, resumable, dedup against local jobs, --max-credits guard |
| 9 | Retries on 408/429/5xx with Retry-After | SDKs | (behavior in huntapi-pp-cli media) generated client retry/backoff | shared by all commands |
| 10 | Shared params fields / is_async / soft_fail | spec components | (behavior in huntapi-pp-cli media) --fields, --is-async, --soft-fail flags | consistent across endpoints |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Score | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|-------|------------------------|------------------|
| 1 | One-shot download to disk | huntapi-pp-cli download | hand-code | 10/10 | Chains submit, poll and file save in one call, and reuses a prior completed job for the same canonical URL from the local store so credits are not spent twice | Use this command to turn one media URL into a local file (or its hosted URL) in a single call. Do NOT use it to submit without waiting; use 'video' or 'audio' instead. Do NOT use it for many URLs; use 'batch' instead. |
| 2 | Free pre-flight for a URL list | huntapi-pp-cli preflight | hand-code | 10/10 | Joins free metadata (cached), local job history and live credits to drop unavailable, too long, too large or already-downloaded URLs and say whether the rest fits the balance | Use this command to filter a URL list and check credits before spending them. Do NOT use it to inspect one URL; use 'media' instead. Do NOT use it to perform downloads; use 'batch' instead. |
| 3 | Local job history | huntapi-pp-cli history | hand-code | 10/10 | The API has no list-jobs endpoint; every job this CLI submits is recorded locally | Use this command to list or filter jobs this CLI submitted. Do NOT use it to fetch one job's live status; use 'huntapi-jobs' instead. To find a job by its media URL, use --url. |
| 4 | Reconcile in-flight jobs | huntapi-pp-cli reconcile | hand-code | 8/10 | Re-polls every unfinished local job, saves finished files and retries failed ones under a credit cap | Use this command to refresh all unfinished or lost jobs at once. Do NOT use it to block on a single job; use 'wait' instead. |
| 5 | Credit spend and runway | huntapi-pp-cli spend | hand-code | 7/10 | Burn rate, runway to the renewal date and drift computed from local jobs plus usage snapshots over time | Use this command for spend history, burn rate and runway. Do NOT use it for the raw current balance; use 'usage' instead. |
| 6 | Dataset/archive manifest | huntapi-pp-cli manifest | hand-code | 7/10 | One row per downloaded file joining metadata, file URL, local path and sha256 | Use this command to produce a file-to-metadata manifest of completed downloads. Do NOT use it for raw job rows with every field; use 'history --json' instead. |

No stubs. Killed candidates and personas: see 2026-12-04-121500-novel-features-brainstorm.md.
