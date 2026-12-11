# socrata-discovery shipcheck

```
  MCP Token Efficiency 10/10
  MCP Remote Transport 10/10
  MCP Tool Design      N/A
  MCP Surface Strategy N/A
  Local Cache          10/10
  Cache Freshness      5/10
  Breadth              9/10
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

  Total: 96/100 - Grade A
  Denominator: infrastructure 180, domain 40
  Note: omitted from denominator: mcp_tool_design, mcp_surface_strategy, auth_protocol, live_api_verification

Sample Output Probe (live command sample)
  Binary refresh: rebuilt (staged binary was older than Go sources)
  Review: pass
  Passed: 6/6  (100% pass rate, 0 skipped)

Gaps:
  - MCP: 6 tools (6 public, 0 auth-required) — readiness: full

Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         12.07s
  validate-narrative  PASS    0         512ms
  dogfood           PASS    0         5.708s
  workflow-verify   PASS    0         34ms
  apify-audit       PASS    0         75ms
  verify-skill      PASS    0         9.714s
  scorecard         PASS    0         11.96s

Verdict: PASS (7/7 legs passed)
```

Verdict: ship
