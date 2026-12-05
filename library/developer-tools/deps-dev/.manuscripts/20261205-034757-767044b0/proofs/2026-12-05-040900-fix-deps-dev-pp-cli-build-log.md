Manifest transcendence rows: 8 planned, 8 built. Phase 3 will not pass until all 8 ship.

# deps-dev-pp-cli build log

## Built
- Generated endpoints (all 8 deps.dev v3 GETs): packages (promoted), versions get/requirements/dependencies, projects get/package-versions, advisories (promoted), query (promoted). Path params are escaped per segment (scoped npm, Go module paths, Maven group:artifact, project ids) - verified live.
- Absorbed row 5: `graph` (DOT / Mermaid) in internal/cli/graph.go.
- Transcendence rows 1-8: audit, scorecard, vet, compare, upgrade, licenses, identify, affected. Shared helpers in internal/cli/depsdev_core.go (types, escaping, bounded fan-out with fetch_failures, graph paths, local graph cache, terminal sanitizer, polite fan-out client).
- Local store: audit caches each graph (dep_graphs) and advisory records (advisories) so `affected` answers offline; it states its coverage and never claims "not affected".
- Tests: internal/cli/depsdev_core_test.go (version ordering, prerelease heuristic, name@version split, license family, graph paths, sanitizer, digest literals, default version, path escaping).

## Decisions
- Removed generator-emitted pm_stale/pm_orphans/pm_load (profiler classified the API as project-management from the `projects` resource). Recorded in .printing-press-patches.
- Fan-out commands default to 10 req/s (generic auto limiter starts at 2 req/s with no rate-limit headers from deps.dev; express audit took 21s). Recorded in .printing-press-patches.
- `upgrade` orders candidates by version components, not publish date (log4j backport lines 2.12.x / 2.3.x were otherwise treated as newer).
- query endpoint flag `--version` renamed `--pkg-version` to avoid colliding with version semantics.

## Deferred
- None of the approved rows. No stubs.

## Generator limitations found
- Profiler archetype keyword "project" misclassifies package-metadata APIs with a `projects` resource as project-management and emits PM workflow commands.
