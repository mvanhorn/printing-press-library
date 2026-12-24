# musicbrainz-pp-cli shipcheck

Verdict: ship. Final run (loop 2): 7/7 legs PASS, scorecard 95/100 Grade A, live sample probe 8/8.

## Loop 1 fixes
- dogfood: removed dead generated helpers requiredInputWaived, hasChangedLocalFlags; wrote discovery/documented-urls.txt; dropped unused youtu.be/wikipedia host literals.
- live probe 503s: added cross-process pacer (flock on a temp-dir lock file) so parallel CLI/MCP processes share MusicBrainz's 1 req/s per-IP budget.
- versions: echo input in output.

## Final run tail
```
  MCP Token Efficiency 10/10
  MCP Remote Transport 5/10
  MCP Tool Design      7/10
  MCP Surface Strategy N/A
  Local Cache          10/10
  Cache Freshness      5/10
  Breadth              10/10
  Vision               10/10
  Workflows            10/10
  Insight              10/10
  Agent Workflow       9/10

  Domain Correctness
  Path Validity           10/10
  Auth Protocol           N/A
  Data Pipeline Integrity 10/10
  Sync Correctness        10/10
  Live API Verification   N/A
  Type Fidelity           5/5
  Dead Code               5/5

  Total: 95/100 - Grade A
  Denominator: infrastructure 190, domain 40
  Note: omitted from denominator: mcp_surface_strategy, auth_protocol, live_api_verification

Sample Output Probe (live command sample)
  Binary refresh: rebuilt (staged binary was older than Go sources)
  Review: pass
  Passed: 8/8  (100% pass rate, 0 skipped)

Gaps:
  - MCP: 37 tools (37 public, 0 auth-required) — readiness: full

Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         24.499s
  validate-narrative  PASS    0         1m56.607s
  dogfood           PASS    0         19.63s
  workflow-verify   PASS    0         50ms
  apify-audit       PASS    0         466ms
  verify-skill      PASS    0         17.735s
  scorecard         PASS    0         23.173s

Verdict: PASS (7/7 legs passed)
```
