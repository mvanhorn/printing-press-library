# OSV CLI Brief

## API Identity
- Domain: open source vulnerability data (OSV schema), aggregated by Google from GHSA, PyPI, Go, RustSec, OSS-Fuzz, Debian, Ubuntu, Alpine, Maven, npm and ~40 other ecosystems.
- Users: developers checking a dependency before upgrading, security engineers triaging CVE/GHSA IDs, CI pipelines and AI agents auditing lockfiles.
- Data profile: read-only JSON. Vulnerability records (id, aliases, summary, details, severity CVSS vectors, affected packages/ranges, references, database_specific). Keyless.
- Homepage: https://osv.dev (API docs https://google.github.io/osv.dev/api/, spec google/osv.dev docs/osv_service_v1.swagger.json)
- Data sources: none (single-service CLI)

## Reachability Risk
- None. api.osv.dev answered GET /v1/vulns/GHSA-jfh8-c2jp-5v3q and POST /v1/query (lodash 4.17.15 -> 5 vulns) without auth on 2026-12-05.
- Probe-safe endpoint used: GET /v1/vulns/{id}

## Top Workflows
1. "Is package@version vulnerable?" -> POST /v1/query with package+version (or purl, or commit).
2. "What is GHSA-xxxx / CVE-xxxx?" -> GET /v1/vulns/{id}, with aliases and fixed versions surfaced.
3. Audit a whole project: parse lockfile(s) locally (package-lock.json, go.sum, requirements.txt, Cargo.lock), POST /v1/querybatch (<=1000 queries/request, next_page_token per result), hydrate details, summarize by severity.
4. Find the minimum fixed version for each vulnerable dependency.
5. Identify a C/C++ library version from file hashes -> POST /v1experimental/determineversion (experimental).

## Table Stakes
- osv-scanner (Google, Go): lockfile scanning, querybatch, hydration, fixed-version hints, JSON/table output. Heavy (container scanning, licenses, guided remediation).
- pip-audit / npm audit / govulncheck: ecosystem-specific audits.
- Community OSV MCP servers: get-by-id and query only.
- Table stakes for us: get by id, query by package/version/purl/commit, batch query with pagination, JSON output, agent-friendly exit codes.

## Data Layer
- Primary entities: vulnerabilities (keyed by id), cached on lookup.
- Sync cursor: none (no list endpoint; data is huge). Store is a lookup cache only; never claim "not found" from local data.
- FTS/search: over cached vulns (summary/details/aliases) for offline recall.

## Product Thesis
- Name: osv-pp-cli
- Why it should exist: a light, agent-native OSV client: one command to audit a lockfile with severity rollup and fix versions, pure HTTP, no execution of project tooling, and an MCP surface where every lookup is marked read-only.

## Build Priorities
1. vulns get / query / querybatch (generated) with JSON bodies.
2. scan <lockfile...>: safe local parsing of package-lock.json, go.sum, requirements.txt, Cargo.lock -> querybatch with pagination -> hydrate -> severity summary + fixed versions.
3. fixes: minimal fixed version per vulnerable package; severity summary command.
4. determineversion (experimental) kept as read-only.
