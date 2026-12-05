# RubyGems CLI Brief

## API Identity
- Domain: Ruby package registry metadata (rubygems.org public JSON API v1/v2).
- Users: Ruby developers, maintainers, security/supply-chain reviewers, dependency auditors, agents answering "is this gem healthy / who owns it / what depends on it".
- Data profile: gems (name keyed), versions (gem + number keyed), owners (handle/id), download counters, activity feeds (latest, just_updated), timeframe version feed.
- Homepage: https://rubygems.org (official registry; API docs https://guides.rubygems.org/rubygems-org-api/)
- Data sources: none (single-service CLI)

## Reachability Risk
- None. Every read endpoint probed 2026-12-05 returned 200 without auth (gems, search, autocomplete, reverse_dependencies, versions, versions/latest, v2 version, v2 contents, attestations, timeframe_versions, downloads, owners gems, gem owners, profiles, activity/latest, activity/just_updated).
- Rate limit: RubyGems.org documents 10 requests/second per IP for API calls; client must throttle to <=10 rps.
- Probe-safe endpoint used: GET /api/v1/gems/rails.json

## Top Workflows
1. Look up a gem: current version, total/version downloads, licenses, source/changelog links, runtime deps.
2. Version history: list all versions with dates, prerelease and platform, find latest, inspect one version (v2) incl. file contents list.
3. Blast radius: reverse dependencies of a gem (who depends on it).
4. Maintainer view: owners of a gem, all gems owned by a handle, public profile.
5. Registry pulse: latest new gems, just-updated gems, versions released in a time window.

## Table Stakes
- `gem search`, `gem info -r`, `gem list -r rails --all` (official gem CLI) equivalents.
- `gems` Ruby client (rubygems/gems): info, search, versions, latest_version, reverse_dependencies, owners, downloads, just_updated, latest.
- JSON output for agents, paging for search (page=N, 30 per page).

## Data Layer
- Primary entities: gems (name), versions (gem+number), owners (gem+handle).
- Sync cursor: none server-side; sync is per-gem fetch of tracked gems.
- FTS/search: gem name + info/summary for offline search of synced gems.

## Product Thesis
- Name: rubygems-pp-cli
- Why it should exist: one keyless, agent-friendly, rate-limited CLI over the whole public RubyGems read surface with a local store, JSON everywhere, and MCP tools; the official `gem` CLI does not expose reverse dependencies, owner portfolios, activity feeds or timeframe queries.

## Build Priorities
1. gems get/search/autocomplete, versions list/latest/get/contents, reverse deps, owners, profiles, downloads, activity feeds, timeframe versions.
2. Rate limiting at 10 rps in client.
3. Novel: gem health summary (latest release age, version count, downloads, owners, rdeps count) and version compare are optional if time allows.

## Reachability Gate
- Decision: PASS
- Evidence: GET https://rubygems.org/api/v1/gems/rails.json -> 200 (no auth)
