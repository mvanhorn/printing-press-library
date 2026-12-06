# deps.dev CLI Brief

## API Identity
- Domain: open source supply-chain metadata (Open Source Insights by Google). Base URL https://api.deps.dev, API v3 (stable).
- Users: security engineers, SREs doing dependency triage, maintainers checking their project's OpenSSF Scorecard, agents doing package due diligence.
- Data profile: read-only, keyless JSON over HTTPS (gRPC-gateway transcoding of google/deps.dev api/v3/api.proto). 8 GET methods: GetPackage, GetVersion, GetRequirements, GetDependencies, GetProject, GetProjectPackageVersions, GetAdvisory, Query. Systems: GO, RUBYGEMS, NPM, CARGO, MAVEN, PYPI, NUGET.
- Homepage: https://deps.dev (docs https://docs.deps.dev/api/v3/)
- Data sources: none (single service)

## Reachability Risk
- None. Live probes 2026-12-05 returned 200 for all 8 methods without auth; unknown package returns 404 text/plain "package not found".
- Path params must be fully percent-encoded (scoped npm `@types/node` -> `%40types%2Fnode`, Go module paths, Maven `group:artifact`, project ids `github.com%2Fuser%2Frepo`). Custom verb suffixes `:requirements`, `:dependencies`, `:packageversions` follow the escaped segment.
- No documented rate limit; be polite (no aggressive fan-out).

## Top Workflows
1. "Is this version safe?" - version detail: licenses, advisories, links, SLSA provenance, default flag, deprecation.
2. Dependency blast radius - resolved dependency graph for a version, then advisories across every node.
3. Package version history - all versions with publish dates, default/latest, deprecation.
4. Repo health - project stars/forks/issues/license plus OpenSSF Scorecard checks.
5. Advisory lookup - OSV advisory title/aliases/CVSS.
6. Query by content hash (sha256 etc. base64) to identify an unknown artifact.

## Table Stakes
- Every v3 GET method as a command with proper escaping.
- --json / --select / table output, agent-friendly errors and exit codes (404 -> not found).
- Competitors: deps.dev web UI; `osv-scanner` (advisory scan of lockfiles, not package metadata); `scorecard` CLI (needs GITHUB_TOKEN, runs checks live); no official deps.dev CLI exists. Python `depsdev` wrapper on PyPI and a few Go clients are thin wrappers.

## Data Layer
- Primary entities: packages (versions list), versions, advisories, projects.
- Sync cursor: none (no list/changes endpoints); cache looked-up entities locally for offline re-query and search. Local store answers only what was fetched; never claim "not found" from local store.
- FTS/search: over cached package names, advisory titles.

## Product Thesis
- Name: deps-dev-pp-cli
- Why it should exist: no official CLI; the API's path escaping and custom verbs are fiddly to curl; the high-value answers (vulnerable deps in a graph, scorecard summary, latest default version) need joins across several calls that the CLI can do in one command.

## Build Priorities
1. All 8 endpoints generated with correct escaping and system enum handling.
2. `audit` - dependency graph + per-node advisory fan-out (bounded concurrency), summary of vulnerable nodes.
3. `latest` / default version resolution for a package.
4. `scorecard` - project scorecard summary (overall score + checks table).
5. `compare` - dependency diff between two versions of a package.
