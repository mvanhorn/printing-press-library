# Wikimedia Pageviews (AQS) CLI Brief

## API Identity
- Domain: Wikimedia Analytics Query Service (AQS) REST API, `https://wikimedia.org/api/rest_v1/metrics/*`. Read-only, keyless, CC0 data.
- Users: researchers, journalists, SEO/marketing analysts, Wikipedia editors and WikiProjects, data scientists tracking public attention, agents answering "how popular is X".
- Data profile: time series (hourly/daily/monthly) of pageviews per article and per project, top-1000 article rankings per day/month, top articles per country, pageviews by country, unique devices, editor/edit/registered-user counts, bytes changed, Commons media request counts.
- Homepage: https://doc.wikimedia.org/generated-data-platform/aqs/analytics-api/ (official docs), https://wikitech.wikimedia.org/wiki/Analytics/AQS/Pageviews
- Data sources: none (single service). Separate `wikipedia` CLI in the library covers article content; this CLI covers traffic and contribution metrics only.

## Reachability Risk
- Low. Probe `GET /metrics/pageviews/per-article/en.wikipedia/all-access/all-agents/Albert_Einstein/daily/20261101/20261103` returned 200. Bursts of ~10 uncached requests in a row returned `429 You are making too many requests` (storage-layer throttling). Docs: "wait for each request to finish before sending another request". A descriptive User-Agent is required; requests without one may be blocked.
- 404 means zero or not-yet-loaded (docs, Troubleshooting). Zero values are omitted from time series, so gaps must be zero-filled for correct sums/charts.
- Spec: apis.guru swagger 2.0 snapshot of the old RESTBase spec (live `?spec` now serves only the Math API). Newer AQS 2.0 endpoints verified live: `pageviews/top-per-country`, `mediarequests/*`.
- Probe-safe endpoint used: GET /metrics/pageviews/per-article/en.wikipedia/all-access/all-agents/Albert_Einstein/daily/20261101/20261103

## Top Workflows
1. Article traffic over a date range ("how many views did Albert_Einstein get last month"), with totals, daily average, and peak day.
2. Compare several articles side by side over the same window (the pageviews.wmcloud.org "Pageviews Analysis" use case).
3. Today's/this month's top articles for a project, optionally per country; spot spikes (trending).
4. Project health: aggregate pageviews, unique devices, active editors, edits, new registered users over time.
5. Media traffic for a Commons file.

## Table Stakes
- Every metrics endpoint exposed with typed flags and sensible defaults (all-access, user agent, daily).
- Friendly dates (YYYY-MM-DD, "last 30 days") converted to the API's YYYYMMDD[HH] format.
- Zero-fill gaps where the API omits zero days; treat 404 as zero with a note.
- JSON/CSV/table output; `--agent` friendly JSON.
- Respectful client: descriptive UA, serial requests, retry with backoff on 429.

Competitors: pageviews.wmcloud.org (web UI, MusikAnimal), `mwviews` (Python, mediawiki-utilities), `pageviewapi` (Python), `pageviews` npm (tomayac). None are agent/CLI-native with a local store.

## Data Layer
- Primary entities: per-article daily pageview series (project, article, date, access, agent, views); top-article snapshots (project, date, rank, article, views).
- Sync cursor: (project, article, date range) keyed; per-key completeness tracked, never assume the store is a full mirror.
- FTS/search: article titles in synced top lists.

## Product Thesis
- Name: wikimedia-pageviews-pp-cli
- Why it should exist: one command answers "how much attention is this topic getting on Wikipedia" with correct zero handling, comparisons, and trend detection, which raw curl and the existing web tool do not do for agents.

## Build Priorities
1. Generated coverage of all metrics/* endpoints (pageviews, unique-devices, editors, edits, edited-pages, bytes-difference, registered-users, legacy pagecounts, mediarequests, top-per-country).
2. Transcendence: `compare` (multi-article), `summary` (totals/avg/peak with zero-fill), `trending` (day-over-day rank/views movers from top lists).
3. Polite transport: UA, 429 backoff, serial fan-out.
