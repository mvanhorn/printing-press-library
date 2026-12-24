# WHO GHO CLI Brief

## API Identity
- Domain: global public-health statistics (WHO Global Health Observatory)
- Users: epidemiologists, public-health analysts, journalists, students, data scientists, agents answering "what is X in country Y" questions
- Data profile: ~3,100 indicators (life expectancy, mortality, disease burden, risk factors, health systems), each a fact table keyed by spatial dim (country/region/world), time dim (year), and up to 3 disaggregation dims (sex, age group, etc.), with NumericValue/Low/High and a display Value string. ~110 dimensions with code lists (COUNTRY 240+ values with WHO region parent).
- Homepage: https://www.who.int/data/gho (official WHO Global Health Observatory; API docs at https://www.who.int/data/gho/info/gho-odata-api)
- Data sources: none (single-service CLI)
- Base URL: https://ghoapi.azureedge.net/api (OData v4, JSON, keyless, read-only, cache-control public max-age=3600)

## Reachability Risk
- Low. Live probes on 2026-12-05 all 200: /Indicator, /Dimension, /DIMENSION/COUNTRY/DimensionValues, /WHOSIS_000001 with $filter/$top/$skip/$select/$orderby/$count=true. Unknown indicator code returns 404 with empty body. $metadata is 12 MB (one EntityType per indicator), do not fetch at runtime. No paging links: the server returns full result sets, so $top/$skip is the only pagination.
- Probe-safe endpoint used: GET /Indicator?$top=2

## Top Workflows
1. Find an indicator by keyword ("life expectancy", "tuberculosis incidence") and get its code.
2. Pull one indicator for one or more countries over a year range, filtered by sex/age.
3. Latest value per country for an indicator, ranked (top/bottom N), optionally within a WHO region.
4. Compare several countries side by side on one indicator, or one country across several indicators (country profile).
5. Look up dimension codes (country ISO3, region codes, SEX_*, AGEGROUP_*) to build filters.

## Table Stakes
- Indicator listing and keyword search (rgho `search_gho`, ghoclient `search`)
- Dimension listing and dimension value listing (rgho `get_gho_values`)
- Indicator data retrieval with OData filters (rgho `get_gho_data` with filter list)
- Raw OData passthrough ($filter/$select/$orderby/$top/$skip)
- CSV/JSON export for analysis

## Data Layer
- Primary entities: indicators (code, name), dimension values (dimension, code, title, parent), facts (indicator, spatial, year, dim1-3, numeric value, low, high)
- Sync cursor: none upstream; full refresh per indicator (rows carry Date = last update timestamp)
- FTS/search: indicator names (offline keyword search across 3,100 indicators), country titles

## Product Thesis
- Name: who-gho-pp-cli
- Why it should exist: the only official interface is raw OData URLs that require knowing indicator codes, dimension codes, and OData date syntax. Existing wrappers are R/Python libraries, not shell- or agent-native. A CLI that resolves names to codes, speaks country names/ISO3, and answers latest/rank/compare/trend questions in one command makes WHO data usable from a terminal and by agents.

## Build Priorities
1. Typed endpoint commands: indicators, dimensions, dimension values, indicator data with OData passthrough.
2. `search` across indicator names (offline after sync, live fallback).
3. `data`-style friendly filters: --country (ISO3 or name), --year/--from/--to, --sex, --region.
4. `latest`, `rank`, `compare`, `trend`, `profile` analytics commands.
5. Local store: sync indicators + countries for offline search and name resolution.

## Competitors
- rgho (CRAN R package, WHO GHO OData client)
- ghoclient (PyPI, Python GHO client)
- WHO R package (rOpenSci, older GHO Athena API, archived)
- No shell CLI or MCP server with name resolution or ranking found.
