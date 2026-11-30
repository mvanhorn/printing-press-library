# Vista Social CLI Brief

## API Identity
- Domain: vistasocial.com; public REST https://api.vistasocial.com/v2; hosted MCP https://mcp.vistasocial.com/mcp.
- Surface: downloaded official OpenAPI 3.0.3, API 2.0.0, 93 POST operations, typed request and response schemas. Vendor article says 76; current raw spec takes precedence. API 1.0 support ends 2026-11-01.
- Data profile: workspace profile groups, social profiles, posts, queues, ideas, media, inbox, tasks/projects, tags, workflows, reports, listening, automations, pages.

## Users
- Agency operator: works across client brands, checks ownership/delivery and social content, needs account-specific evidence and explicit authorization for external writes. Authorized investigating/building this CLI, using the logged-in browser, and now OAuth MCP with no purchase.
- An agency content manager planning the coming week: resolves client profile IDs, reviews drafts/scheduled/failed posts and approvals, catches empty calendar days before delivery.
- A community manager opening the social inbox each working day: filters unanswered comments/DMs and prioritizes stale items; publishes replies only with an authorized request.
- An account/reporting lead reviewing clients each week: collects profile and post metrics, reconciles date ranges and spots missing/failed delivery without hand-copying reports.
These roles/rituals are grounded in the official MCP guide, official agency article, CLI command inventory, and Bobe operating context; they are workflow inferences, not invented interviews.

## Reachability Risk
- REST spec GET 200 application/json from https://vistasocial.com/openapi.json; API-docs HTML GET 200 client-rendered shell. Exact API contract is the JSON spec.
- Local UI states the current plan excludes API-key integrations. No key was created or rotated. Purchasing an upgrade is outside scope.
- Official MCP OAuth is available in the same UI; user explicitly selected it. Metadata GET 200 advertises authorization code + PKCE S256, dynamic registration and refresh tokens. Unauthenticated MCP responds invalid_token/Missing credentials.
- Official help-center raw request returned HTTP 403; web search/open can read the article. This does not imply the MCP API is blocked.
- Probe-safe endpoints: REST POST /v2/me and /v2/networks/list; MCP whoami and listNetworks. POST is also used for reads; mutation classification MUST follow operation semantics, not HTTP verb.

## Top Workflows
1. Monday planning: resolve client/profile IDs, retrieve the next week of scheduled/draft/review/failed posts and queues, identify delivery gaps.
2. Daily community triage: list inbox items per client, surface unresolved/old items, prepare reply previews.
3. Weekly account review: retrieve daily profile metrics and published-post performance over the same date window; compare only supported metrics.
4. Approval handoff: inspect posts and workflow state; preview requested changes and require explicit confirmation for execution.
5. Offline follow-up: sync bounded client data, search a local snapshot, disclose freshness and incomplete collections rather than infer missing records.

## Table Stakes
- dawid-ai/vista-social-cli: profiles/groups; list/create posts; list/create comments; daily/post analytics; list/reply inbox; JSON/table; dry-run; typed errors; relative-date presets; skill docs.
- Official hosted MCP: whole available platform capability catalog, role-scoped OAuth and tool discovery. No public source repo identified. Installed tool metadata exposes a broader family list than the old CLI.
- Check of dawid-ai/vista-social-cli issue tracker returned zero issues, so no reported 403/blocked/deprecated/rate-limit evidence there. Repository default is master; raw main/README.md returns 404 and master/README.md returns 200.
- No separate credible PyPI wrapper found in the focused search. No official public SDK found. Do not claim otherwise.

## Data Layer
- Highest-gravity entities: profile groups -> profiles -> posts and inbox; projects -> tasks; tags; request-scoped reports.
- Persist raw normalized records plus resource, IDs, profile/group linkage and fetch time. Snapshot scope/filter and completeness must be retained.
- No uniform server cursor; endpoint-specific limit/offset/date filters. Never claim all records if only a bounded page was fetched.
- Offline FTS across cached entities; parameterized read-only SQL. No credential/token values in SQLite, generated source or proof.

## Auth / Runtime
- Primary: official hosted MCP via OAuth PKCE with loopback redirect and secure local credential persistence. No browser required after login. Every endpoint operation maps to a discovered MCP tool by its request schema name/capability identity, validated against tools/list.
- Optional REST: x-api-key header from VISTA_SOCIAL_API_KEY (existing npm CLI convention); never put credentials in URLs.
- MCP supports JSON-RPC initialize, tools/list and tools/call over streamable HTTP; handle JSON/SSE content, pagination, protocol-level errors and isError.
- Read-only live testing only. Write commands preview by default; execution is never part of live testing without separate exact authorization.
- Rate budget: REST default 60/min; MCP documented higher budget. Honor 429/Retry-After and avoid replaying ambiguous writes.

## User Vision
Build a Vista Social CLI. Use the currently logged-in Chrome account. User permitted creating a key, but plan disallows it; user then explicitly approved using official OAuth MCP without buying anything.

## Product Thesis
- Name: vistasocial-pp-cli (Vista Social).
- Why: terminal access on an OAuth-enabled paid plan without buying an API add-on, typed platform coverage, safe writes, offline multi-client work and evidence-based operational checks.

## Build Priorities
1. Correct OAuth/MCP runtime integrated with generated typed commands; discovery/version/error handling, credential storage and write previews.
2. Functional platform coverage from current spec and verified MCP tool mapping; typed JSON and truthful filtering.
3. Local snapshot/sync/search and client operational checks selected at absorb gate.
4. Tests for transport, auth, all-POST read semantics, scope/freshness, and no unintended writes; real read-only dogfood.

## Sources
- https://vistasocial.com/openapi.json (raw captured)
- https://mcp.vistasocial.com/.well-known/oauth-authorization-server (raw observed)
- https://support.vistasocial.com/hc/en-us/articles/40393513382043-Connect-Your-AI-Assistant-to-Vista-Social-MCP-integration
- https://support.vistasocial.com/hc/en-us/articles/44656690553371-OAuth-2-0
- https://vistasocial.com/insights/mcp-for-agencies
- https://github.com/dawid-ai/vista-social-cli (README raw inspected; issue tracker empty)
- https://vistasocial.com/settings/preferences/integrations (logged-in UI inspected 2026-10-29)

## Ecosystem source verification
- Official Anthropic external_plugins listing contains no Vista Social plugin.
- dawid-ai/vista-social-cli source uses legacy GET endpoints profiles/groups/posts/comments/data/daily/data/posts/inbox and api-key header. Absorb workflows and formats, never carry legacy routes into the new API2 runtime.
- Official public MCP catalog documents tools beyond the93 REST operations (such as datasets and help); preserve access using remote tools/call with dynamic schema discovery rather than pretending they are REST endpoints.
- DeepWiki request returned a generic page without useful indexed wiki content; no architecture findings claimed.
- Focused npm/PyPI/SDK/plugin/automation/MCP searches found no additional credible implementation beyond the community TypeScript CLI and hosted official MCP. Marketing readmes and unrelated Vista projects excluded.
- Installed official MCP whoami completed successfully and returned name/email fields. This proves the connected account access only, not the future CLI's OAuth flow.

## Confirmed user-facing limits (2026-10-29)
- listPostComments reads publication comments/replies; inboxAction(action=reply) sends public replies on supported networks, subject to role/plan restrictions (tool notes Premium Integrations may be required).
- addInternalComment is a team-only note and never promises a standalone public comment.
- Facebook Groups, including private groups, support planning and reminder publishing only. Direct posting, group-comment replies/moderation and group analytics are unavailable. Source: https://support.vistasocial.com/hc/en-us/articles/29625007580827-Connecting-your-Facebook-Group-to-Vista-Social and /26557754742683-Facebook-profile-types-explained-Pages-Groups-Personal.

## User priority: custom thumbnails
Explicitly requested during build. Confirmed official request fields for video upload, per-post cover, existing library cover, and frame offsets in seconds. Domain validation and mocked tools/call acceptance added; no live write was authorized or performed. Video processing and native Shorts limits disclosed.

## User priorities confirmed
- Custom video thumbnails: own cover image or chosen video-frame time; covered by existing media/post operations. Protocol/validation mock tests pass; no real content upload or modification during tests.
- User selected full read-only live matrix on2026-10-29 and reiterated no publication in the social accounts. All external writes remain previews/simulated.
- Professional paid plan is active, but the Integrations UI still excludes API-key creation. OAuth remains the verified account transport; REST support is implemented but not live-authenticated here.
