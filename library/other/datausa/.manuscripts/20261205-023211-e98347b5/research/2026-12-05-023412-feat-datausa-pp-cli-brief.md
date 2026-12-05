# Data USA CLI Brief

## API Identity
- Domain: US public statistics (Census ACS 1/5-year, PUMS, BLS, IPEDS, NCES, elections, CPI) served by Data USA's Tesseract OLAP server.
- Users: journalists, analysts, students, civic-tech and real-estate/site-selection researchers, AI agents answering "how many people / what income / what jobs in X".
- Data profile: ~134 cubes; each cube = measures (Population, Household Income, Average Wage...) x dimensions (Geography hierarchy Nation>State>County>Place>Tract/Zip/MSA/PUMA, Year, industry/occupation/race/etc). Aggregated rollups, read-only, keyless.
- Homepage: https://datausa.io (brand site; API host is api.datausa.io)
- Data sources: none (single service)

## Reachability Risk
- None. Live probes 2026-12-05: GET /tesseract/ -> 200 {"module":"tesseract-olap","version":"0.23.3"}; /tesseract/cubes 200 (134 cubes); data.jsonrecords, data.csv, members all 200 without credentials.
- Official machine-readable spec: https://api.datausa.io/openapi.json (FastAPI, OpenAPI 3.1). Docs page https://datausa.io/about/api/ is JS-rendered.
- Legacy API (DataUSA/datausa-api /api/?show=...) is retired; Tesseract is the current surface.

## Top Workflows
1. Discover: which cubes exist for a topic (income, population, jobs, education), what measures and levels each has.
2. Resolve a place name to a geography member ID (Seattle -> 16000US5363000) via members search.
3. Query a rollup: measure by geography and year, with time=Year.latest, top N, sort, growth.
4. Compare places side by side for a set of measures (population, median income, poverty).
5. Export CSV for spreadsheets.

## Table Stakes
- List cubes, show cube schema, list/search members, run data queries with every Tesseract param (drilldowns, measures, include/exclude, time, top, sort, growth, ranking, filters, limit/offset, parents, properties), CSV output.

## Data Layer
- Primary entities: cubes (name, topic, subtopic, dataset, table_id, measures, levels), members per level.
- Sync cursor: none (catalog is small; full refresh).
- FTS/search: offline search over cube names/topics/measures/levels so agents find the right cube without paging 140KB JSON.

## Product Thesis
- Name: datausa-pp-cli
- Why it should exist: the Tesseract query language is powerful but opaque (cube names like acs_ygsi_gender_by_industry_c_5, member IDs like 04000US53). No CLI or MCP exists. A CLI that finds the right cube, resolves place names, and returns compact rows turns Data USA into a one-line answer source for agents.

## Build Priorities
1. Generated endpoint commands for cubes, cube schema, members, data query, status.
2. Cube finder (offline search over cube catalog by topic/measure/level).
3. Place resolver + place profile/compare commands.
4. Trend / latest helpers with growth.
