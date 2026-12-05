# HuntAPI novel-features brainstorm (subagent output, 2026-12-04)

## Customer model
Sources: brief has `## User Vision` (e); no `## Codebase Intelligence` (f skipped).

- **Maya, ML data engineer (speech/transcription datasets).** Today: Python script on huntapi-python (audio/download mp3 + max_duration, wait_for_job, requests.get the S3 link, hand-appended CSV); cannot answer "which source URL produced which mp3?" or "which URLs did I already pay for?". Ritual: weekly 200-500 podcast/YouTube URLs to capped audio plus a dataset manifest. Frustration: a crash halfway means re-spending credits on URLs that already finished ($99/500).
- **Karim, backend dev at a content-aggregation / social-listening startup.** Today: video/download with webhook_url for TikTok/IG/X clips; lost webhooks mean lost jobs (no list-jobs endpoint); checks credits and renewal in the dashboard. Ritual: daily ingestion, weekly credits vs renewal check. Frustration: no job ledger, no burn rate, can't see stuck Queued/Running jobs.
- **Lea, archivist / OSINT researcher.** Today: local yt-dlp (ffmpeg, site breakage, IP blocks); checks availability/length/size by hand; stores file + metadata JSON side by side. Ritual: weekly archive of URL lists with full metadata. Frustration: paid credits for deleted, 3-hour or huge videos; manual file-metadata pairing.
- **Theo's research agent (LLM agent of a solo builder).** Today: huntapi-mcp submit, poll loop, fetch S3 URL: 3+ tool calls per URL. Ritual: several ad-hoc media requests a week. Frustration: no single-call async, re-spends credits on URLs it already fetched.

## Candidates (pre-cut)
1. download <url> [--audio] [--save DIR] [--reuse] (a): submit, wait, save file, record job; reuse prior completed job. Keep.
2. preflight <file|-> [--max-duration] [--max-size] [--out] (a)(b)(c): free metadata per URL, drop unavailable/too long/too big/already downloaded, credits verdict vs live usage. Keep.
3. jobs list [--status] [--since] [--url] [--endpoint] (c): local job ledger. Keep.
4. jobs reconcile [--since] [--save] [--retry-failed --max-credits] (a)(c): re-poll non-terminal jobs, save files, capped retry. Keep.
5. spend [--by day|week|endpoint|extractor] [--since] (c): burn rate, runway to renewal, drift. Keep.
6. manifest [--since] [--status] [--format jsonl|csv] (c): file-to-metadata manifest. Keep.
7. inspect <url...> (a): subset of media metadata / preflight.
8. estimate <file> (a): subset of preflight.
9. credits (a): wrapper of usage get.
10. seen <url> (b): folded into download --reuse and jobs list --url.
11. jobs save <id> (a): equals --save on jobs wait.
12. gate <file> (b): stats 403 unless enabled; engine mapping unknown.
13. expand <playlist> (b): playlist entries undocumented.
14. transcribe <url> (a): external STT dependency.
15. failures --by extractor (c): covered by framework analytics.
16. smoke (e): duplicates doctor + usage get + --dry-run.

## Survivors
| # | Feature | Command | Score | Buildability | How It Works | Long Description | Persona |
|---|---------|---------|-------|--------------|--------------|------------------|---------|
| 1 | One-shot download to disk | download | 10/10 | hand-code | POST video|audio download, poll jobs/{id}, GET result.response; local reuse on canonical URL; pp:data-source live | Use this command to turn one media URL into a local file (or its hosted URL) in a single call. Do NOT use it to submit without waiting; use 'video download' or 'audio download' instead. Do NOT use it for many URLs; use 'batch' instead. | Maya, Lea, agent |
| 2 | Free pre-flight for a URL list | preflight | 10/10 | hand-code | free media/metadata per URL (cached), local jobs, live usage; kept/dropped + verdict; pp:data-source auto | Use this command to filter a URL list and check credits before spending them. Do NOT use it to inspect one URL; use 'media metadata' instead. Do NOT use it to perform downloads; use 'batch' instead. | Lea, Maya |
| 3 | Local job history | jobs list | 10/10 | hand-code | local jobs table; pp:data-source local | Use this command to list or filter jobs this CLI submitted. Do NOT use it to fetch one job's live status; use 'jobs get' instead. Do NOT use it for free-text title search; use 'search' instead. | Karim, Maya, agent |
| 4 | Reconcile in-flight jobs | jobs reconcile | 8/10 | hand-code | non-terminal local jobs to jobs/{id}; optional save and capped retry vs live usage; pp:data-source live | Use this command to refresh all unfinished or lost jobs at once. Do NOT use it to block on a single job; use 'jobs wait' instead. | Karim, Maya |
| 5 | Credit spend and runway | spend | 7/10 | hand-code | local jobs + usage_snapshots + live usage; burn, runway, drift; pp:data-source computed | Use this command for spend history, burn rate and runway. Do NOT use it for the raw current balance; use 'usage get' instead. | Karim |
| 6 | Dataset/archive manifest | manifest | 7/10 | hand-code | local join jobs + metadata snapshots + saved files (path, sha256); pp:data-source local | Use this command to produce a file-to-metadata manifest of completed downloads. Do NOT use it for a raw table dump; use 'export' instead. | Maya, Lea |

## Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| inspect | single URL = media metadata; list = preflight | preflight |
| estimate | its output is preflight's verdict line | preflight |
| credits | wrapper of usage get; runway moved to spend | spend |
| seen | one-row lookup folded into download --reuse / jobs list --url | download |
| jobs save | = --save on jobs wait / jobs reconcile | jobs reconcile |
| gate | stats 403 unless enabled; unverifiable | preflight |
| expand | playlist entries undocumented | preflight |
| transcribe | external STT dependency | download |
| failures | framework analytics covers it | spend |
| smoke | doctor + usage get + --dry-run | jobs list |
