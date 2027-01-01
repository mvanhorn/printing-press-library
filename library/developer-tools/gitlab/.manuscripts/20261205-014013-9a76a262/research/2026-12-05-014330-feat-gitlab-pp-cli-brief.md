# GitLab CLI Brief

## API Identity
- Domain: GitLab REST API v4 (https://docs.gitlab.com/ee/api/rest/), served at https://gitlab.com/api/v4 and at `https://<host>/api/v4` on any self-managed instance.
- Users:
  - A downstream maintainer who depends on GitLab-hosted upstreams (F-Droid, Inkscape, GNOME, KDE, Wireshark, GitLab Runner) and checks each week whether a new release or tag landed and what changed between tags.
  - A release manager or packager (distro maintainer, Homebrew/Nix packager) who needs release notes, asset links and the tag diff for a version bump without cloning.
  - An SRE or contributor checking whether CI on an upstream's default branch or a given MR is green before pinning a version.
  - An AI coding agent asked "what's the status of upstream issue X / MR Y on gitlab.com" or "read file Z from that GitLab repo" with no GitLab token available.
  - An OSS researcher comparing activity across a GitLab group (open MR backlog, stale issues, top contributors).
- Data profile: public projects, groups, issues, merge requests, releases, tags, branches, commits, repository files/trees, pipelines and pipeline jobs, user lookup by username, project events, forks, starrers, topics.
- Homepage: https://gitlab.com (official GitLab product site; API docs at docs.gitlab.com).
- Data sources: none (single-service CLI).

## Reachability Risk
- Low. Unauthenticated GETs on gitlab.com return 200 with `RateLimit-Name: throttle_unauthenticated_api`, `RateLimit-Limit: 500` per minute per IP (probed 2026-12-05).
- Tier/permission hints from 4xx body: `{"message":"401 Unauthorized"}` on notes, discussions, labels, milestones, members, jobs (project-level), environments, deployments, snippets, commit statuses, /search, /version, /metadata. `403 Forbidden` on `/users/:id` for anonymous callers and on releases for projects that restrict the Releases feature (gitlab-org/gitlab).
- Probe-safe endpoint used: GET /api/v4/projects?search=gitlab&per_page=1

## Top Workflows
1. Find a public project (search by name/topic, or resolve `group/sub/project` path) and get a one-screen summary: stars, forks, default branch, last activity, languages, latest release, latest pipeline status.
2. Triage issues and merge requests of a public project: filter by state, labels, author, milestone, search text, updated_after; read one issue/MR with participants, commits, diffs, approvals, related MRs.
3. Release tracking: list releases and tags, show a release's notes and assets, compare two tags (commits + diffs).
4. CI health: list pipelines by ref/status, latest pipeline for a ref, pipeline jobs and test report summary.
5. Read code without cloning: repository tree, file content (decoded), raw file, branches, commits, commit diff and refs.

## Table Stakes
- glab (official GitLab CLI): issue/mr/release/ci/repo view and list. Needs auth for almost everything, including reads of public data.
- python-gitlab CLI (`gitlab project list` etc.), @gitbeaker/rest (npm), go-gitlab: full CRUD SDKs, token-oriented.
- GitLab MCP servers (official GitLab Duo MCP, community `@modelcontextprotocol/server-gitlab`): token-required, write-heavy.
- Table stakes for this CLI: project search/get, issue list/get, MR list/get, releases, tags, branches, commits, files, tree, pipelines, user lookup, `--base-url`/host override for self-managed GitLab, JSON output, pagination.

## Data Layer
- Primary entities: projects, issues, merge_requests, releases, tags, pipelines.
- Sync cursor: `updated_after` on issues/MRs; `order_by=updated_at` on pipelines; page/per_page with `X-Next-Page` header.
- FTS/search: issue and MR titles/descriptions, project name/description, release notes.

## Codebase Intelligence
- Auth: none for this CLI (keyless). GitLab supports PRIVATE-TOKEN / Bearer; deliberately not used.
- Rate limiting: 500 req/min unauthenticated on gitlab.com; `RateLimit-*` headers; 429 with Retry-After.
- Pagination: offset (`page`, `per_page` max 100, `X-Total`, `X-Next-Page`) everywhere; keyset on /projects.
- Project id: numeric id or URL-encoded full path (`gitlab-org%2Fgitlab`).

## Product Thesis
- Name: gitlab-pp-cli
- Why it should exist: glab and every SDK assume a token. Agents and people often only need to read public GitLab data (a dependency's release notes, a project's CI health, open MRs on an upstream). This CLI does that keyless, against gitlab.com or any self-managed host, with agent-native JSON, a local store for issues/MRs/releases, and compound commands (project summary, release diff, CI health) that take several API calls by hand.

## Build Priorities
1. Curated keyless spec: projects, groups, issues, MRs, releases, tags, branches, commits, files, tree, pipelines, users-by-username, events, forks, topics.
2. Path-or-id project argument (auto URL-encode `group/project`) and `--base-url` host override.
3. Compound commands: project summary, release diff (compare tags), CI health for a ref, MR digest.
4. Local store + FTS over issues/MRs/releases.
