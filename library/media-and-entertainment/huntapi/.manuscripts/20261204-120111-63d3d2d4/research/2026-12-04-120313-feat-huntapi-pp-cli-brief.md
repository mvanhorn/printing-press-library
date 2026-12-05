# HuntAPI CLI Brief

## API Identity
- Domain: media download and metadata extraction. One async REST API that turns a public media URL (YouTube incl. Shorts and lives, TikTok, Instagram, Facebook, X, Vimeo, Twitch, Reddit, Dailymotion, SoundCloud and more, plus Gemini/ChatGPT/Claude/NotebookLM share links) into a hosted video/audio file (S3 link) and/or rich yt-dlp-style metadata.
- Users: developers building content aggregation, AI analysis/training pipelines (transcription, clipping, dataset building), social listening and archiving tools; agents that need a file or metadata for a media URL without running yt-dlp/ffmpeg locally.
- Data profile: low-cardinality account data (usage, credits, packs) plus a stream of jobs (id, args, status, progress, result.response file URL, result.metadata). Metadata objects are wide (title, duration, channel, engagement, codecs, resolution, chapters, subtitles, filesize).
- Homepage: https://www.huntapi.com (title "Hunt : Video to API"; pricing at /pricing; docs at https://docs.huntapi.com; dashboard at https://app.huntapi.com).

## Reachability Risk
- None. Official, documented API with a published OpenAPI 3 spec at https://app.huntapi.com/openapi (fetched 2026-12-04; newer and richer than older copies). Server https://api.huntapi.com. Auth is a single `x-api-key` header (securityScheme ApiKeyAuth). Env var: HUNTAPI_API_KEY (same name as the official Node CLI @huntapi/cli and SDKs).
- `/v1/stats` is enabled per account: HTTP 403 means "contact support to activate it". Treat 403 there as a feature gate, not an auth failure.
- Probe-safe endpoints: `GET /v1/usage` (free, account-scoped) and `GET /v1/media/metadata` (free: 0 credits).

## API surface (6 paths, 8 operations)
- `GET /v1/media/metadata?query=`: free; file size + full metadata, no download. Supports `fields`, `is_async`, `soft_fail`.
- `GET|POST /v1/video/download`: 1 credit; async, returns `{job_id}`. Params: query (required), download_type (audio_video|audio|video, default audio_video), max_duration (seconds), video_quality (best|1080p|720p|480p|360p; over 1h auto-capped to 720p), video_format (mp4|webm|mkv), webhook_url, webhook_authorization.
- `GET|POST /v1/audio/download`: 1 credit; async, returns `{job_id}`. Params: query, download_type (default audio), max_duration, audio_quality (default best), audio_format (default mp3), webhook_url, webhook_authorization.
- `GET /v1/jobs/{id}`: poll. status Queued | Running | CompletedJob (and failure states), progress 0-100, success, result.{response (file URL), metadata}, timings.
- `GET /v1/usage`: credits remaining, subscription, one-time packs, quotas, rate limits, renewal date.
- `GET /v1/stats?engine=&path=`: last-hour health (health, success_rate, avg_response_time_ms).
- Shared query params: `fields` (dot-notation projection), `is_async` (202 + job_id), `soft_fail` (HTTP 200 with `error` in body).
- Errors: `{ "error": "..." }` with 400/401/402/403/500. 402 = out of credits.

## Pricing facts (huntapi.com/pricing, 2026-12-04)
- 1 download = 1 credit regardless of length or size; metadata is free. Free 10 credits (1 rps), Premium $99/500, Startup $299/2,000 (3 rps), Startup+ $499/5,000 (5 rps). Credits are expensive, so the CLI must make spend visible and avoid accidental duplicate downloads.

## Top Workflows
1. "Give me this video as a file": submit download, wait with progress, then save the hosted file locally (or print the URL). Today this needs 3 manual steps (POST, poll jobs, fetch the S3 link).
2. Inspect before paying: free metadata/file size check on one URL or a list, to filter long, huge or unavailable items before spending credits.
3. Batch: download a list of URLs (file or stdin) with bounded concurrency, resumable, de-duplicated against what was already downloaded.
4. Audio extraction for transcription pipelines: audio-only mp3 with max_duration.
5. Account hygiene: credits left, pack status, renewal date; engine health before a large batch.

## Table Stakes
- Every endpoint as a typed command (media metadata, video download, audio download, jobs get, usage, stats) with flags named after API params; `--json`, `--fields` projection passthrough, `--soft-fail`.
- Async handling: `--wait` with progress polling and timeout; webhook flags.
- Clear exit codes for 401/402/403; 402 message pointing to credits.
- Competitors: yt-dlp (local, free, but needs ffmpeg, breaks often, IP blocks), cobalt.tools (self-host or rate-limited public instance), assorted RapidAPI downloaders (per platform). The official @huntapi/cli (Node) is a thin endpoint mirror: no waiting, no file save, no batch, no history.

## Data Layer
- Primary entities: jobs (id, endpoint, query URL, args, status, progress, success, response URL, title, duration, created/completed), media metadata snapshots (URL to title, channel, duration, filesize, extractor), usage snapshots.
- Sync cursor: none server-side (no list-jobs endpoint). The local store records every job this CLI submits, so `jobs list`, resume and de-dup work offline.
- FTS/search: titles, channels and URLs of downloaded and inspected media.

## User Vision
- The user owns HuntAPI. Live tests are run by the user with their own key (HUNTAPI_API_KEY); the agent never reads the user's keys file. Downloads cost real credits, so the live matrix should keep download calls minimal.

## Product Thesis
- Name: huntapi-pp-cli ("HuntAPI")
- Why it should exist: one command from a media URL to a local file or clean metadata, with free pre-flight inspection, credit-aware batch downloads, resumable jobs and a local history. Neither the raw API nor the thin official CLI gives you that, and it avoids yt-dlp/ffmpeg breakage on your own IP.

## Build Priorities
1. Endpoint mirror: metadata, video download, audio download, jobs get, usage, stats.
2. `download --wait --save`: submit, poll with progress, save file to disk (or print URL); `jobs wait <id>`.
3. `inspect` for one URL or a list (free), with size/duration filters; `estimate` credits for a batch.
4. `batch` downloads from file/stdin: concurrency, resume, de-dup against local history, credit guard (stop before exceeding remaining credits).
5. Local store: `jobs list/history/search`, `credits` summary (usage + packs).

## Example media URLs (from the HuntAPI spec and docs examples)
- https://www.youtube.com/watch?v=Z5YP8kznWZs (spec examples for media metadata, video and audio download, jobs args)
- Hosted results are served from https://s3.huntapi.com/videos/<id>.<ext>
