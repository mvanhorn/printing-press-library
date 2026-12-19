# endoflife.date CLI Brief

## API Identity
- Domain: software lifecycle data. endoflife.date tracks release cycles, active-support end (eoas), end-of-life (eol), extended support (eoes), LTS flags and latest patch versions for ~490 products (languages, frameworks, OSes, databases, cloud services, devices).
- Users: platform/SRE teams, security and compliance auditors, dependency-upgrade planners, CI pipelines that gate on EOL runtimes, AI agents answering "is X still supported".
- Data profile: read-only, keyless, static JSON served from Netlify edge (regenerated roughly daily; `generated_at` / `last_modified` in every envelope). Full dump at /products/full is ~2.9 MB for all 490 products.
- Homepage: https://endoflife.date (API docs https://endoflife.date/docs/api, OpenAPI at https://endoflife.date/docs/api/v1/openapi.yml)
- Data sources: none (single-service CLI)

## Reachability Risk
- None. Probe GET /api/v1/products/python returned 200 with schema_version 1.2.1, no auth, CDN cached. No documented rate limit; the project asks clients to be considerate, so the full dump plus a local store is the polite access pattern.
- Probe-safe endpoint used: GET /api/v1/products/python

## Top Workflows
1. Is my version still supported? product + release cycle -> eol/eoas dates, maintained flag, latest patch.
2. Stack audit: check a list of product@version pairs (python@3.9, nodejs@18, postgresql@13) for EOL risk in one call, CI-friendly exit code.
3. Upcoming EOL radar: everything going EOL within N days across all (or a category/tag of) products.
4. Compare release cycles of a product (support windows side by side) or compare cycles across products.
5. Lookup by identifier: purl/cpe/repology -> product (e.g. pkg:npm/react).

## Table Stakes (competitors)
- norwegianblue (hugovk, PyPI) - the incumbent CLI: per-product release table, multiple formats (markdown, rst, html, csv, tsv, json), color-coded eol cells, --show-release-date, product list.
- eol / endoflife npm packages and GitHub Action wrappers: fetch a product, check one version.
- endoflife.date web pages: per-product tables, categories and tags browsing.
- Must match: list products, show product release table, show one release, latest release, categories, tags, identifiers, json/csv output.

## Data Layer
- Primary entities: products (name, label, category, tags, aliases, links) and releases (product, name, releaseDate, isLts, eoasFrom, eolFrom, eoesFrom, isMaintained, latest.name/date).
- Sync cursor: whole-dataset snapshot from /products/full keyed on `last_modified`; a sync is all-or-nothing (complete mirror flag recorded only after a full unfiltered sync).
- FTS/search: product name, label, aliases, category, tags.

## Product Thesis
- Name: endoflife-pp-cli
- Why it should exist: norwegianblue answers one product at a time. Real questions are portfolio questions: "which of these 12 runtimes in my stack are past or near EOL", "what goes EOL across all databases in the next 180 days". One synced snapshot answers those offline, in milliseconds, with agent-friendly JSON and CI exit codes.

## Build Priorities
1. Generated endpoint coverage for all 12 read endpoints (products, product, release, latest, categories, tags, identifiers).
2. `stack check product@version ...` (and from a file) with exit code on EOL / near-EOL.
3. `upcoming --days N [--category] [--tag]` across the synced snapshot.
4. `compare <product> [cycles...]` and cross-product compare of support windows.
5. `sync` of /products/full into SQLite + `search` across products.

## Reachability Gate
- Decision: PASS
- Evidence: GET https://endoflife.date/api/v1/products -> 200
