Manifest transcendence rows: 8 planned, 8 built. Phase 3 will not pass until all 8 ship.

# lemmy-pp-cli build log

## Slice 1: foundation
- Generated from hand-written internal YAML spec (11 keyless GET endpoints; search placed under `site search` because `search` is a reserved framework resource name).
- Single-endpoint resources were promoted by the generator: `users` (GET /user), `modlog` (GET /modlog), `federation` (GET /federated_instances) run as top-level commands. Long-description redirects point at these promoted names.
- Added internal/cli/lemmy_helpers.go: lemmyGet, clientForInstance (per-host client reusing config/TLS/timeouts), instanceAPIBase, JSON path helpers, qualifiedName (name@host from actor_id), parseWindow, sortedCounts, apiErrorCode.

## Slice 2: transcendence (8/8)
- thread: GET /post + paged /comment/list, tree rebuilt from comment.path; --focus, --max-depth, --max-comments; dogfood curtails to 100 comments.
- federation summary: one /federated_instances call rolled up by state/software/version; --domain.
- modlog digest: paged /modlog bucketed by action/moderator/community/target within --since; --community resolves name to id.
- communities compare: per-community /community lookups; per-row error for unknown communities.
- communities mods: /community moderators + /user per moderator; --limit bounds N+1, dogfood curtails to 5.
- users activity: paged /user grouped by community, top items by score.
- posts crossposts: /search type_=Url, exact URL match by default (--loose keeps all hits).
- instance compare: /site per host via clientForInstance; unreachable hosts reported per row.
- All novel commands: `pp:data-source live`, mcp:read-only, dry-run short-circuit, machine output before human empty-state prose.

## Tests
- internal/cli/lemmy_helpers_test.go: instanceAPIBase, parseWindow, qualifiedName, buildCommentTree (nesting, orphans, max-depth), normalizeLinkURL, modlogAction.

## Gate
- Per-row `--help` resolution: 9/9 OK. dogfood novel_features_check: planned 8, found 8.
