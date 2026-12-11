# NPPES NPI Registry CLI Brief

## API Identity
- Domain: US healthcare provider identity. CMS's NPPES NPI Registry public search API (`GET https://npiregistry.cms.hhs.gov/api/?version=2.1`), one query endpoint, keyless.
- Users: health-tech engineers, revenue-cycle and credentialing staff, payer/provider-data teams, researchers, and agents that need to resolve "who is this provider" from an NPI, a name, a specialty, or a location.
- Data profile: ~8M NPI records. Each result has `number`, `enumeration_type` (NPI-1 individual, NPI-2 organization), `basic` (names, credential, sex, status, enumeration/certification/last-updated dates, authorized official for orgs), `addresses` (MAILING + LOCATION), `practiceLocations`, `taxonomies` (code, desc, license, state, primary), `identifiers`, `other_names`, `endpoints`, epoch timestamps.
- Homepage: https://npiregistry.cms.hhs.gov/ (docs at /api-page, an Angular SPA; parameter docs extracted from the page bundle main-7IF4M6HP.js).
- Data sources: none (single-service CLI).

## API contract (from the raw docs bundle and live probes, 2026-12-05)
- Params: `number` (exactly 10 digits), `enumeration_type` (NPI-1|NPI-2, needs other criteria), `taxonomy_description` (exact description/specialty or trailing `*` after 2 chars), `name_purpose` (AO|PROVIDER), `first_name`, `use_first_name_alias` (True|False, default True), `last_name`, `organization_name`, `address_purpose` (LOCATION|MAILING|PRIMARY|SECONDARY), `city`, `state` (needs other criteria), `postal_code` (wildcard ok), `country_code` (alone only if not US), `limit` (1-200, default 10; values >200 clamp to 200), `skip`, `pretty`, `version=2.1` (required).
- Wildcards: trailing `*` after at least 2 characters on name, org, taxonomy, city, postal fields.
- Errors come back as HTTP 200 with `{"Errors":[{"description","field","number"}]}` (e.g. "04 No valid search criteria provided", "06 NPI must be 10 digits", "07 Field state requires additional search criteria"). The CLI must treat that envelope as a failure with a nonzero exit.
- Not found: HTTP 200 `{"result_count":0,"results":[]}`.
- Result ceiling: the registry caps searches at the first ~2100 results; page with skip+limit.
- Rate limiting: since 2024-06-25 NPPES limits queries per hour and says bulk lookups must use the monthly DDS/dissemination file. The CLI should throttle politely and not offer unbounded bulk crawling.

## Reachability Risk
- Low. Live probes returned 200 from CloudFront (SEA) for lookup, name, taxonomy, org-wildcard, and postal searches. No auth. The only risk is the hourly query cap, so batch features must be paced.

## Top Workflows
1. Look up an NPI and get a clean summary: name/org, type, status, primary taxonomy, primary practice address and phone.
2. Search providers by name + state/city/zip, or by specialty (taxonomy) + location ("cardiologists in Seattle, WA").
3. Validate a list of NPIs (roster check): Luhn check digit offline, then confirm each is active and still matches the expected name/taxonomy.
4. Search organizations by name with wildcard and see the authorized official.
5. Export flattened results (one row per provider, or per taxonomy/address) as CSV/JSON for spreadsheets and pipelines.

## Table Stakes (from ropensci/npi (R, 38 stars), npyi (PyPI), adesigns/nppes-api, eliotk/npi-registry-mcp-server and ~5 other NPI MCP servers)
- Search with all registry filters; lookup by number.
- Pagination beyond 200 (ropensci `npi_search` pages automatically up to the cap).
- Flatten nested JSON into tabular rows (`npi_flatten`).
- NPI check-digit validation (`npi_is_valid`, Luhn over "80840"+first 9 digits).
- Summary view (`npi_summarize`).

## Data Layer
- Primary entities: provider (NPI record), taxonomy assignment, address.
- Sync cursor: none (no change feed). Local store caches looked-up records with `last_updated` and `last_updated_epoch` so repeat lookups and roster checks can be served offline, and changes can be detected on refresh.
- FTS/search: FTS over cached provider names, org names, taxonomy descriptions, cities.

## Product Thesis
- Name: npi-registry-pp-cli
- Why it should exist: the existing tools are an R package and thin MCP wrappers. None gives a terminal/agent user a single binary that turns the 200-on-error API into honest exit codes, validates NPIs offline before spending a rate-limited call, checks a whole roster with pacing, and caches what it has seen.

## Build Priorities
1. `providers search` (all filters, wildcard aware, auto-paging to the cap) and `providers get <npi>` with an agent-friendly summary.
2. Errors-envelope handling: HTTP 200 + `Errors` maps to a typed error and nonzero exit.
3. `validate` offline Luhn check (no network), and `roster check` that validates then looks up each NPI with pacing and reports active/deactivated/not-found/mismatch.
4. Flattened output (`--flatten` rows per provider, taxonomy, address) and CSV.
5. Local cache + FTS over looked-up providers; `taxonomy` helper to search taxonomy descriptions seen locally.

## Reachability Gate
- Decision: PASS
- Evidence: GET /api/?version=2.1&number=1003000126 returned 200 (2026-12-05)
