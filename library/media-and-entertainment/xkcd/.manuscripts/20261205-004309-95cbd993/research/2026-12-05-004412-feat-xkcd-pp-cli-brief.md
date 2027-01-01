# xkcd CLI Brief

## API Identity
- Domain: webcomic metadata (xkcd by Randall Munroe). Official keyless JSON interface documented at https://xkcd.com/json.html
- Endpoints: `GET https://xkcd.com/info.0.json` (current comic), `GET https://xkcd.com/{num}/info.0.json` (comic by number). Comic 404 intentionally returns HTTP 404. Random: `https://c.xkcd.com/random/comic/` 302-redirects to `http://xkcd.com/<n>/` (HTML), so random is better done client-side (pick 1..latest, skip 404).
- Fields: num (int), title, safe_title, alt, transcript (often empty for comics after ~#1600), img, link, news, year/month/day (strings).
- Users:
  - An AI agent in a chat or coding session asked "is there an xkcd for this?" that needs to find the right comic by topic and quote its alt text without hallucinating a number.
  - A Slack/Discord bot operator who posts the new comic each Mon/Wed/Fri and a "random xkcd" on request, and needs a dependable latest-check plus an offline random pool.
  - A long-time reader / writer who wants to cite a half-remembered comic ("the one about standards", "the one with the woodpecker") from the terminal, and browse comics from a given year or on today's date.
  - A data hobbyist who keeps a local mirror of all metadata (and optionally images) and wants stats like comics per year or which ones have transcripts.
- Data profile: ~3,333 small immutable records (one per comic), append-only, ~1 new comic every few days. Whole archive is a few MB.
- Homepage: https://xkcd.com (the docs page is on that host).
- Data sources: none (single-service CLI).

## Reachability Risk
- None. curl to info.0.json and /614/info.0.json returned 200 at 2026-12-05 08:43Z, /404/info.0.json returns 404 by design. No auth, CORS-free, Fastly/varnish cached (Cache-Control max-age=300). No documented rate limit; be polite: serial or low-concurrency sync with a delay and a UA.

## Top Workflows
1. Latest comic: `xkcd-pp-cli latest` (title, alt, img URL, date).
2. Specific comic: `xkcd-pp-cli comic 614`.
3. Random comic: `xkcd-pp-cli random` (from local store when synced, else live num pick).
4. Offline search: `xkcd-pp-cli sync` then `xkcd-pp-cli search "woodpecker"` across title, alt, transcript (FTS).
5. Agent helpers: `explain`-free "relevant xkcd for a topic" (ranked search), date lookups ("comics from 2009"), `open` URL printing, image download.

## Table Stakes (from competitors)
- latest / by number / random (npm xkcd, @ffflorian/xkcdjs, PyPI xkcd-wrapper, xkcd.py, cli-xkcd)
- title search with fuzzy filter (dotcs/xkcd-cli with fzf)
- offline index + transcript search (evaporei/xkcd, alessio/xkcdfind)
- image download (trapd00r/xkcd)
- MCP: latest/by-number/random (Pipeworx XKCD MCP, xkcd-mcp on glama)

## Data Layer
- Primary entities: comic (num PK).
- Sync cursor: highest synced num; incremental sync fetches latest num then fills gaps (skip 404). Immutable records, so no re-fetch needed except `--force`.
- FTS/search: title, safe_title, alt, transcript.

## User Vision
- API: xkcd JSON interface (slug: xkcd). Purpose: an agent fetches the latest or a specific comic, a random comic, and searches a locally synced archive of titles/alt text/transcripts. Keep request rates polite. (Orchestrator briefing, agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.)

## Product Thesis
- Name: xkcd-pp-cli
- Why it should exist: existing tools do one of fetch or fuzzy-title search; none combine polite incremental sync, full-text search over alt text + transcripts, date filters and agent-native JSON/MCP in one binary.

## Build Priorities
1. comic latest / comic get <num> (generated from spec)
2. sync (polite, incremental, gap-filling, 404-aware) + search (FTS over title/alt/transcript)
3. random (offline-first), on-this-day / by-date listing, stats
4. image download, url print

## Reachability Gate
- Decision: PASS
- Evidence: GET https://xkcd.com/info.0.json -> 200 at 2026-12-05T08:50:09Z
