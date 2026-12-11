# npi-registry-pp-cli shipcheck

## Run 1
validate-narrative FAIL: it ran the staged binary from generate time (build/stage/bin, 00:50), which predates the hand-built commands; the scorecard leg then rebuilt it. All other legs PASS. Scorecard 88/100 A.

## Run 2 (no source changes)
Verdict: PASS
Verdict: WARN
Overall Verdict: workflow-pass
Verdict: pass
  Total: 88/100 - Grade A
  Passed: 5/5  (100% pass rate, 0 skipped)
  verify            PASS    0         10.035s
  validate-narrative  PASS    0         767ms
  dogfood           PASS    0         7.533s
  workflow-verify   PASS    0         108ms
  apify-audit       PASS    0         183ms
  verify-skill      PASS    0         21.394s
  scorecard         PASS    0         3.351s
Verdict: PASS (7/7 legs passed)

## Scorecard
  Total: 88/100 - Grade A
  Denominator: infrastructure 190, domain 40
  Note: omitted from denominator: mcp_surface_strategy, auth_protocol, live_api_verification
  Output Modes         10/10
  Auth                 10/10
  Error Handling       8/10
  Terminal UX          10/10
  README               10/10
  Doctor               10/10
  Agent Native         10/10
  MCP Quality          10/10
  MCP Desc Quality     10/10
  MCP Token Efficiency 10/10
  MCP Remote Transport 10/10
  MCP Tool Design      7/10
  Local Cache          10/10
  Cache Freshness      5/10
  Breadth              9/10
  Vision               9/10
  Workflows            10/10
  Insight              10/10
  Agent Workflow       9/10
  Path Validity           10/10
  Data Pipeline Integrity 7/10
  Sync Correctness        10/10

## Known WARNs
- dogfood: 3 generated dead helpers in helpers.go; framework sync is a no-op because the single endpoint is not syncable (store is filled by lookups instead).

Verify pass rate before/after: PASS/PASS. Scorecard before/after: 88/88.

Final recommendation: ship

## Run 3 (after phase 14-17 fixes)
Verdict: PASS (7/7 legs). Scorecard 88/100 Grade A. Staged binary rebuilt manually first to avoid the stale-binary validate-narrative failure.
