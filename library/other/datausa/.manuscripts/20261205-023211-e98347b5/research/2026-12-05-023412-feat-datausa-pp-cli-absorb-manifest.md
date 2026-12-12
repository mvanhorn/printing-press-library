# Data USA absorb manifest
Accepted under overnight batch authorization (2026-12-05), lane policy rev 2: agent decision, read-only scope, nothing requires keys or paid plans, no stubs.

## Absorb Manifest
### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---|---|---|---|
| 1 | Server status | Tesseract /tesseract/ | (generated endpoint) server | doctor-friendly health |
| 2 | List cubes | Tesseract /cubes, DataUSA/datausa-tutorials | (generated endpoint) cubes list | --json/--select/--compact |
| 3 | Cube schema | Tesseract /cubes/{name} | (generated endpoint) cubes get | agent-shaped output |
| 4 | Member lookup and search | Tesseract /members | (generated endpoint) members | --search, --limit |
| 5 | Aggregated data query with every Tesseract param | Tesseract /data, DataUSA/datausa-api | (generated endpoint) data | every param a flag |
| 6 | CSV export | Tesseract data.csv | (behavior in datausa-pp-cli data) --csv global output flag | spreadsheet-ready |
| 7 | Offline cube catalog | none | datausa-pp-cli sync | SQLite + FTS over cubes |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | Why Only We Can Do This | Long Description |
|---|---|---|---|---|---|---|
| 1 | Place resolver | place find | 8/10 | hand-code | Fans /members out across geography levels and ranks hits; the API needs one call per guessed level | Use this command to turn a place name into Data USA geo IDs across all geography levels. Do NOT use this command for non-geography members such as occupations or industries; use 'members' instead. |
| 2 | Measure coverage | measure find | 8/10 | hand-code | Local join over the cube catalog (measure x level x cube x dataset); no measure index exists upstream | Use this command to find which cubes hold a specific measure at a given geography level. Do NOT use this command for free-text catalog search across topics; use 'search' instead. |
| 3 | Place profile | place profile | 8/10 | hand-code | Merges latest values from several ACS cubes (population, median household income, median property value, wage Gini) into one record | Use this command for a single place's headline facts. Do NOT use it to put several places side by side; use 'place compare' instead. |
| 4 | Place compare | place compare | 8/10 | hand-code | Queries each measure's cube once for all places and joins on geo ID; the API cannot join across cubes | Use this command to compare two or more places on the same measures. Do NOT use it for one place's profile ('place profile') or one place over time ('place trend'). |
| 5 | Place trend | place trend | 7/10 | hand-code | Picks the right cube for a headline measure, pulls N years, adds year-over-year change and CAGR | Use this command to see one place's measure over time. Do NOT use it to compare places in a single year; use 'place compare' instead. |
| 6 | Ranked screen | rank | 7/10 | hand-code | Ranks child geographies of a parent by a measure, optional second-measure threshold from another cube intersected on geo ID | Use this command to rank or screen many geographies by a measure. Do NOT use it for arbitrary custom cube queries; use 'data' instead. |
