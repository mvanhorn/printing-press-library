Manifest transcendence rows: 7 planned, 7 built. Phase 3 will not pass until all 7 ship.

# gitlab-pp-cli build log

## Built
- Foundation: generated store/sync/search over the 42-endpoint keyless spec (projects, groups, issues, merge requests, releases, repository, pipelines, users, topics). GITLAB_BASE_URL overrides the host for self-managed GitLab.
- Absorbed rows 1-31: generated endpoint commands under `projects ...`, `groups ...`, `users ...`, `topics`; operationIds rewritten to clean verbs (list, get, list-tags, compare, get-raw-file, ...). Project ids accept `group/sub/project` paths (escaped by the generated client).
- Transcendence (hand-code, internal/cli):
  1. releases diff (releases_diff.go): compare + releases; version-range filter for releases, date window for branch refs; build-file flagging.
  2. projects brief (projects_brief.go): 6 calls; releases 403 falls back to latest tag with a note.
  3. pipelines health (pipelines_health.go): pass rate, median wall minutes, flaky same-SHA, failing job names, latest test summary, --sha green check.
  4. merge-requests digest (merge_requests_digest.go): 7 calls collapsed; per-file +/- from diff text.
  5. issues fixed-in (issues_fixed_in.go): related MRs -> merge/squash commit -> tag refs (paged, up to 500); prefers main tags over namespaced helper tags.
  6. upstream check (upstream_check.go): fan-out; last-seen tags in local SQLite table upstream_seen keyed by base URL; --since window mode.
  7. groups pulse (groups_pulse.go): bounded fan-out (6) across group projects; null (not zero) on partial failures.
- Shared helpers + table tests: gitlab_novel_helpers.go, gitlab_novel_helpers_test.go.

## Live acceptance (pre-shipcheck)
- projects brief gitlab-org/gitlab-runner: stars 2599, latest tag v19.4.6, latest release v19.5.5, main pipeline success, 0 fetch failures. gitlab-org/gitlab: releases_note set (403), latest tag shown.
- releases diff v17.5.0..v17.6.0: 186 commits, 111 files, build files Makefile/go.mod/go.sum, releases in range v17.5.3..v17.6.0 only.
- pipelines health main --last 15: 10 success / 3 failed / 2 canceled, failing job names resolved, test summary present.
- merge-requests digest 8022: 2 commits, 2 files, +28 -0, related issue 29497.
- issues fixed-in 29497: merged-unreleased (MR merged 2026-12, no tag yet). 29659: released, first tag v15.11.0.
- upstream check: first run baseline, second run unchanged, --since 365d marks new.
- groups pulse inkscape --limit 5: 5 rows, sorted stalest-first, 0 failures.

## Deferred / dropped
- Token-only endpoints (notes, discussions, labels, milestones, members, project jobs, search, version) dropped per keyless lane policy. No stubs.

## Generator notes
- OpenAPI v3 operationIds (getApiV4ProjectsIdIssues) produce command names like `get-api-v4-projects-id`; fixed by rewriting operationIds in the trimmed spec.
- Response-schema ID fallback warnings for name-keyed resources (tags, branches, releases); harmless.
