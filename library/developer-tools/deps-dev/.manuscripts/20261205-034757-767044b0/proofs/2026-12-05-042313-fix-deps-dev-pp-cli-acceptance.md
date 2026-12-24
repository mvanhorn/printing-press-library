# Acceptance Report: deps-dev

Level: Full Dogfood (live, keyless API)
Tests: 147/147 passed (83 framework rows skipped by the runner: profile/learnings/feedback fixtures and mutating framework commands)
Novel features checked: 8/8, coverage not hollow

Failures on the first live run (5/144), all fixed:
- affected: accepted a malformed id with exit 0. Fix: OSV/alias id validation, usage error exit 2.
- graph happy_path and json_fidelity: first example piped into Graphviz. Fix: plain first example; piping guidance moved to Long.
- query happy_path and json_fidelity: bare 'query' returns HTTP 400. Fix: usage error without a key or hash, real example and pp:happy-args.
- identify was hollow: positional label did not match pp:happy-args. Fix: label renamed to digest-or-artifact.

Fixes applied before this run (phase 4.8 to 4.95): fail-on and deny gates exit 5 on incomplete data, SPDX expression deny matching, release outranks pre-releases, compare fails on partial advisory data, unchecked nodes flagged in the cache, scorecard inconclusive checks sort last, alias dedupe, null CVSS when absent, stderr sanitization.

Printing Press issues (retro):
- Generic 404 hint names a 'list' command the CLI does not have.
- AGENTS.md emits tenant credential boilerplate for keyless APIs.
- Profiler archetype keyword "project" classified the deps.dev projects resource as project management and emitted pm_stale/pm_orphans/pm_load.
- Auto rate limiter starts at 2 req/s with no headers to climb on, which makes graph fan-out slow.

Gate: PASS
