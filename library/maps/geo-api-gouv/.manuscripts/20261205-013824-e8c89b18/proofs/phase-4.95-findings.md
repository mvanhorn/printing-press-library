# Phase 17 local code review findings (geo-api-gouv-pp-cli)

Review path: direct reviewer subagent dispatch (one general-purpose agent covering correctness, security, maintainability) over hand-written internal/cli files. Out of scope: internal/cliutil, internal/mcp/cobratree.

Security: all SQL uses bound parameters; no secrets; keyless API; stdin capped at 8MB. No findings.

| # | Severity | File | Finding | Fix | Status |
|---|----------|------|---------|-----|--------|
| 1 | medium | rank.go, rollup.go, audit_codes.go, resolve.go | lowercase/unpadded --dept/--region silently matched nothing | normalizeTerritoryCode (trim, upper, pad, validate, exit 2) | fixed, tested |
| 2 | medium | near.go | --radius results silently capped by default --limit 10 | limit ignored with --radius unless set explicitly | fixed, verified (27 communes in 20 km/5000+ of Rennes) |
| 3 | low-medium | geo_common.go | ASCII \b in St/Ste regex mangled Stéphane, Éste | Unicode-aware token rewrite | fixed, tested |
| 4 | low | rollup.go | non-ErrNoRows DB error swallowed | returned as error | fixed |
| 5 | low | resolve.go | single no-match printed no JSON envelope | envelope printed before exit 3 | fixed, verified |

Autofix rounds: 1. go vet clean, go test 271 passed.
