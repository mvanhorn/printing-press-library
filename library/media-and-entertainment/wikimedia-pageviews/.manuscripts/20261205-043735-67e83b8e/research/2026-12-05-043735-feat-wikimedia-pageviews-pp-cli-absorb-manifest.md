# wikimedia-pageviews-pp-cli Absorb Manifest

Decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Accepted recommended scope: read-only, keyless, no stubs.

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Per-article pageviews time series | mwviews article_views / pageviewapi.per_article | (generated endpoint) pageviews per-article | typed flags, --json/--csv/--select, UA + 429 backoff |
| 2 | Project aggregate pageviews | mwviews project_views / pageviewapi.aggregate | (generated endpoint) pageviews aggregate | same |
| 3 | Top 1000 articles for a day/month | mwviews top_articles / pageviewapi.top | (generated endpoint) pageviews top | agent-shaped output |
| 4 | Pageviews by country for a project | AQS docs | (generated endpoint) pageviews top-by-country | same |
| 5 | Top articles per country | AQS 2.0 docs | (generated endpoint) pageviews top-per-country | same |
| 6 | Unique devices | pageviewapi / AQS docs | (generated endpoint) unique-devices get | same |
| 7 | Editors aggregate and top editors | AQS docs | (generated endpoint) editors aggregate / top-by-edits / top-by-net-bytes-difference / top-by-absolute-bytes-difference | same |
| 8 | Edits aggregate and per-page | AQS docs | (generated endpoint) edits aggregate / per-page | same |
| 9 | Edited pages aggregate, new, top lists | AQS docs | (generated endpoint) edited-pages aggregate / new / top-by-edits / top-by-net-bytes-difference / top-by-absolute-bytes-difference | same |
| 10 | Bytes difference (net/absolute, aggregate/per-page) | AQS docs | (generated endpoint) bytes-difference net-aggregate / net-per-page / absolute-aggregate / absolute-per-page | same |
| 11 | New registered users | AQS docs | (generated endpoint) registered-users new | same |
| 12 | Legacy pagecounts (2008-2016) | AQS docs | (generated endpoint) legacy pagecounts-aggregate | same |
| 13 | Commons media requests (aggregate, per-file, top) | AQS docs (mediarequests) | (generated endpoint) mediarequests aggregate / per-file / top | same |
| 14 | Compare several articles over one window | pageviews.wmcloud.org Pageviews Analysis | wikimedia-pageviews-pp-cli compare | serial polite fan-out, zero-filled, one table |
| 15 | Date presets (latest N days, YYYY-MM-DD input) | pageviews.wmcloud.org | (behavior in wikimedia-pageviews-pp-cli summary) --days / --start/--end accept YYYY-MM-DD | no manual YYYYMMDDHH formatting |
| 16 | CSV/JSON export | pageviews.wmcloud.org download | (behavior in wikimedia-pageviews-pp-cli compare) global --csv/--json | scriptable |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Score | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|-------|------------------------|------------------|
| 1 | Article summary with zero-fill | summary | hand-code | 10/10 | Zero-fills omitted days and 404s, computes total/avg/median/peak and change vs the prior window (two calls) | Use this command for one article's headline stats over a window. Do NOT use this command for several articles side by side; use 'compare' instead. Do NOT use it to find unusual days; use 'spikes' instead. |
| 2 | Trending movers with noise filter | trending | hand-code | 9/10 | Diffs two top lists, filters Main_Page/Special:/"-" noise, reports movers and new entrants | Use this command for today's movers in a project's top list. Do NOT use this command for one article's history in top lists; use 'top-history' instead. |
| 3 | Project health report | health-report | hand-code | 8/10 | Joins five monthly endpoints into one table with month-over-month deltas | none |
| 4 | Spike detector | spikes | hand-code | 8/10 | Rolling-median spike detection over a zero-filled series | Use this command to find unusual days for an article. Do NOT use this command for totals or averages; use 'summary' instead. |
| 5 | Traffic breakdown and bot check | breakdown | hand-code | 7/10 | Serial fan-out over access and agent splits with a bot-suspect flag | none |
| 6 | Top-list history | top-history | hand-code | 6/10 | Local SQLite over top-list snapshots saved by trending/top-history --fetch; reports coverage explicitly | Use this command for one article's record in saved top lists. Do NOT use this command for today's movers; use 'trending' instead. |
| 7 | Attention gap | attention-gap | hand-code | 5/10 | Joins per-article pageviews with per-page edits to rank popular but rarely edited pages | none |

Stubs: none.
