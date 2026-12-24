# xkcd-pp-cli Absorb Manifest

Accepted under lane policy rev 2 (agent decision under overnight batch authorization (2026-12-05)): full recommended scope, read-only only, nothing needs a key or paid plan, so nothing was dropped. No stubs.

## Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-------------|--------------------|-------------|
| 1 | Latest comic | npm xkcd, @ffflorian/xkcdjs, Pipeworx XKCD MCP | xkcd-pp-cli comics latest | --json/--select, MCP tool, stored on read |
| 2 | Comic by number | all wrappers and MCPs | xkcd-pp-cli comics get | typed 404 handling, agent JSON |
| 3 | Random comic | @ffflorian/xkcdjs, xkcd-mcp | xkcd-pp-cli random | offline-first from synced store, live fallback that skips #404 |
| 4 | Title fuzzy search | dotcs/xkcd-cli (fzf) | (behavior in xkcd-pp-cli search) FTS over title/alt/transcript | offline, scriptable |
| 5 | Offline index + transcript search | evaporei/xkcd, alessio/xkcdfind | xkcd-pp-cli sync | polite incremental sync, 404-aware, resumable |
| 6 | Image download | trapd00r/xkcd | xkcd-pp-cli download | single comic image to a file |
| 7 | Print comic URL | npm xkcd CLI | (behavior in xkcd-pp-cli cite) permalink https://xkcd.com/<num>/ in every citation | agent-quotable |

## Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Relevant xkcd ranking (9/10) | relevant | hand-code | Field-weighted FTS ranking over the synced corpus; the API has no search | Use this command to find the best xkcd to cite for a topic or situation, ranked with a snippet. Do NOT use it for raw keyword lookup across all fields or for listing every match; use 'search' instead. |
| 2 | Citation formatter (8/10) | cite | hand-code | Multi-format citations (md, slack, plain, html, bibtex) from store with live fallback | Use this command to produce a formatted citation for known comic numbers. Do NOT use it to inspect raw comic fields; use 'comics get' instead. |
| 3 | Fresh-comic check (8/10) | fresh | hand-code | Stateful seen-max cursor in SQLite, gap-filled, --exit-code returns 2 when nothing is new | Use this command in cron/bot loops to get only comics not yet seen. Do NOT use it to just show the current comic; use 'comics latest' instead. |
| 4 | On this day (7/10) | on-this-day | hand-code | Calendar-day query across years from local store | Use this command for anniversary/throwback lookups by calendar day across years. Do NOT use it for a year or date range; use 'published' instead. |
| 5 | Date browse (7/10) | published | hand-code | Date window queries impossible live | Use this command to list comics in a year, month or date range. Do NOT use it for same-day-across-years lookups; use 'on-this-day' instead. |
| 6 | Reference resolver/linter (7/10) | refs | hand-code | Validates xkcd references in text against the store and live latest | none |
| 7 | Incremental image mirror (7/10) | mirror | hand-code | Resumable polite bulk image mirror with manifest.json, skips #404/interactive | Use this command to keep a full local image mirror in sync. Do NOT use it for one comic; use 'download' instead. |


Note (build, agent decision under overnight batch authorization 2026-12-05, lane policy rev 2): command paths normalized to the generated `comics` resource; row 7 permalink lives in `cite` output. fresh exit 2 moved behind --exit-code so the default happy path exits 0. Same scope.
