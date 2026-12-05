# Phase 4.95 local code review: nominatim-pp-cli

Review path: direct subagent dispatch (correctness, security, maintainability) over hand-written files.
Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.

Fixed:
- osmf_policy.go: trailing-dot FQDN bypassed public-host detection. Now trimmed; test added.
- osmf_policy.go: SetBaseURL kept an adaptive limiter on switch to public host. Now always installs a fixed limiter at <=1 rps.
- Cross-process pacing: added publicPacer transport (client hook) with a shared stamp file, so back-to-back CLI and MCP processes stay at 1 rps on the public host. Test added.
- mcp/tools.go: MCP clients set NoCache=true. Cache now stays on for the public host (OSMF caching requirement).
- batch.go: exit 0 when every row failed. Now exits 5 after printing rows.
- batch.go: dropped mcp:read-flags file (arbitrary local file read over MCP).
- freshness.go: help text now states HTTP errors exit 5, not 1.
- novel_geo.go: NaN/Inf rejected in validateLatLon.

Accepted / not fixed (low/nit):
- parseCoordinate edge cases (decimal comma "45,5", unanchored DMS, minutes>=60): low impact, documented as known.
- server-diff empty OSM key collapse and 0 offset on parse error: rare, low.
- where/distance silently ignoring extra input: nit.
- store keyed by place_id across instances: low; store is a cache.
- 24h TTL also applies to generated status: freshness uses GetNoCache; status can be stale, acceptable.

Autofix summary: 8 findings autofixed in place in 1 round (listed above for the publish patch record).
Template-shape retro candidates:
- internal/mcp/tools.go newMCPClientFromConfig sets NoCache=true unconditionally (medium). Template forces no-cache over MCP even for read-only, cache-required APIs. Patched locally because the OSMF policy requires caching; machine fix belongs in the template (respect a spec-level cache requirement).
- internal/mcp/tools.go builds one client per tool call, so per-process limiters don't bound concurrent calls (medium). Mitigated by the cross-process pacer hook.
Out-of-scope retro candidates: none.
Convergence: findings cleared at round 1; 5 low/nit accepted as listed.
Review path: direct subagent dispatch, personas correctness/security/maintainability. /simplify skipped for lane time box.
