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
