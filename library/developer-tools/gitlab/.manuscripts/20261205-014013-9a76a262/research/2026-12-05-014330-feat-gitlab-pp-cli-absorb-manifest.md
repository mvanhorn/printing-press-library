# GitLab CLI Absorb Manifest

Gate decision: accepted recommended scope, read-only and keyless only; token-required endpoints dropped (not stubbed). Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.

Sources: glab (gitlab.com/gitlab-org/cli), python-gitlab, @gitbeaker/rest, gitlab.com/gitlab-org/api/client-go, GitLab MCP servers (zereight/gitlab-mcp, modelcontextprotocol gitlab server).

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Search/list public projects | glab repo search; python-gitlab projects.list | (generated endpoint) projects list | Keyless, --search/--topic/--order-by, JSON/select |
| 2 | View project | glab repo view; gitlab MCP get_project | (generated endpoint) projects get | Accepts group/sub/project path or numeric id |
| 3 | List project issues with filters | glab issue list; gitlab MCP list_issues | (generated endpoint) issues list | state/labels/author/search/updated_after filters, no token |
| 4 | View issue | glab issue view; gitlab MCP get_issue | (generated endpoint) issues get | Keyless |
| 5 | Issue statistics | python-gitlab issues_statistics | (generated endpoint) issues statistics | Counts by state in one call |
| 6 | Related MRs for an issue | python-gitlab issue.related_merge_requests | (generated endpoint) issues related-merge-requests | Keyless |
| 7 | List merge requests | glab mr list; gitlab MCP list_merge_requests | (generated endpoint) merge-requests list | Filters, keyless |
| 8 | View MR | glab mr view; gitlab MCP get_merge_request | (generated endpoint) merge-requests get | Keyless |
| 9 | MR commits | python-gitlab mr.commits | (generated endpoint) merge-requests commits | Keyless |
| 10 | MR diffs/changes | glab mr diff; gitlab MCP get_merge_request_diffs | (generated endpoint) merge-requests diffs | Paginated diffs |
| 11 | MR participants and approvals | python-gitlab mr.participants/approvals | (generated endpoint) merge-requests participants | Keyless |
| 12 | MR pipelines | glab ci status (mr) | (generated endpoint) merge-requests pipelines | Keyless |
| 13 | List releases | glab release list; gitlab MCP list_releases | (generated endpoint) releases list | Keyless |
| 14 | View release | glab release view | (generated endpoint) releases get | Notes + asset links |
| 15 | List/view tags | python-gitlab tags.list | (generated endpoint) tags list | Keyless, search/order |
| 16 | List/view branches | glab repo branches (via api) ; python-gitlab branches | (generated endpoint) branches list | Keyless |
| 17 | List commits / view commit | python-gitlab commits; gitlab MCP list_commits | (generated endpoint) commits list | ref/path/since/until filters |
| 18 | Commit diff and refs | python-gitlab commit.diff/refs | (generated endpoint) commits diff | Keyless |
| 19 | Compare refs | python-gitlab repository_compare | (generated endpoint) repository compare | Keyless |
| 20 | Get file contents | gitlab MCP get_file_contents; glab api | (generated endpoint) files get | Keyless, decoded content |
| 21 | Raw file | python-gitlab files.raw | (generated endpoint) files raw | Raw bytes to stdout |
| 22 | Repository tree | gitlab MCP get_repository_tree | (generated endpoint) repository tree | path/ref/recursive |
| 23 | Contributors and languages | python-gitlab repository_contributors/languages | (generated endpoint) repository contributors | Keyless |
| 24 | List pipelines / latest pipeline | glab ci list / ci status | (generated endpoint) pipelines list | ref/status/source filters |
| 25 | View pipeline, pipeline jobs, test report summary | glab ci view; gitlab MCP get_pipeline/list_pipeline_jobs | (generated endpoint) pipelines get | Keyless |
| 26 | User lookup by username, user projects/starred/events/status | python-gitlab users.list | (generated endpoint) users list | Keyless |
| 27 | Groups, group projects, subgroups | glab (api); gitlab MCP list_group_projects | (generated endpoint) groups list | Keyless |
| 28 | Project events, forks, starrers | python-gitlab events/forks | (generated endpoint) projects events | Keyless |
| 29 | Topics | python-gitlab topics | (generated endpoint) topics list | Keyless |
| 30 | Self-managed host | glab --hostname / GITLAB_HOST | (behavior in gitlab-pp-cli doctor) base URL override via GITLAB_BASE_URL / config | Works against any GitLab |
| 31 | Offline search over issues/MRs/releases | none (all tools are live-only) | (behavior in gitlab-pp-cli search) FTS over synced rows | Offline, composable |

Dropped (need a token on gitlab.com, keyless lane): issue/MR notes and discussions, labels, milestones, project members, project jobs list, environments, deployments, snippets, commit statuses, global /search, /version, /metadata, all write operations (create/update/merge/approve/close).

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Release diff | gitlab-pp-cli releases diff | hand-code | Joins compare + releases (tag fallback) and classifies changed paths, flags build-file touches | Use this command to see what changed between two versions of one project. Do NOT use this command to find which of several projects released; use 'upstream check' instead. |
| 2 | Project brief | gitlab-pp-cli projects brief | hand-code | Six keyless calls composed into one agent-shaped summary | Use this command for a quick snapshot of one project. Do NOT use this command for CI pass-rate or flakiness; use 'pipelines health' instead. |
| 3 | CI health | gitlab-pp-cli pipelines health | hand-code | Aggregates pipelines, failed-pipeline jobs and test summary into pass rate, flaky pairs, top failing jobs | Use this command for CI reliability on a ref or commit. Do NOT use this command for a general project overview; use 'projects brief' instead. |
| 4 | MR digest | gitlab-pp-cli merge-requests digest | hand-code | Collapses MR get/commits/diffs/approvals/participants/pipelines/related issues into one record | Use this command for a full one-shot picture of one MR. Do NOT use this command for raw diffs only; use 'merge-requests diffs' instead. |
| 5 | Fixed-in | gitlab-pp-cli issues fixed-in | hand-code | Chains issue -> related MRs -> merge commit -> tag refs | none |
| 6 | Upstream check | gitlab-pp-cli upstream check | hand-code | Multi-project sweep with last-seen tags kept in local SQLite | Use this command to sweep many projects for new releases. Do NOT use this command for the contents of a release; use 'releases diff' instead. |
| 7 | Group pulse | gitlab-pp-cli groups pulse | hand-code | Per-project fan-out in a group sorted by staleness | none |

Stubs: none.
