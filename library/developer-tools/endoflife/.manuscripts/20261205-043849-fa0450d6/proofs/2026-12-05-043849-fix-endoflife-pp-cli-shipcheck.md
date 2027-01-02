
=== verify ===
warning: skipping GET "/": could not derive resource name
Runtime Verification: <runstate>/slot-11-86b194bf/runs/20261205-043849-fa0450d6/working/endoflife-pp-cli/endoflife-pp-cli
Mode: mock

COMMAND                        KIND         HELP   DRY-RUN  EXEC     SCORE
agent-context                  write        PASS   PASS     PASS     3/3
api                            local        PASS   PASS     PASS     3/3
categories                     read         PASS   PASS     PASS     3/3
compare                        read         PASS   PASS     FAIL     2/3
doctor                         local        PASS   PASS     PASS     3/3
feedback                       write        PASS   PASS     PASS     3/3
fresh                          write        PASS   PASS     PASS     3/3
identifiers                    read         PASS   PASS     PASS     3/3
learnings                      read         PASS   PASS     PASS     3/3
local-data                     write        PASS   PASS     PASS     3/3
playbook                       write        PASS   PASS     PASS     3/3
products                       read         PASS   PASS     PASS     3/3
profile                        write        PASS   PASS     PASS     3/3
recall                         read         PASS   PASS     PASS     3/3
resolve                        read         PASS   PASS     FAIL     2/3
stack                          read         PASS   PASS     PASS     3/3
tags                           read         PASS   PASS     PASS     3/3
teach                          write        PASS   PASS     PASS     3/3
teach-lookup                   write        PASS   PASS     PASS     3/3
teach-pattern                  write        PASS   PASS     PASS     3/3
teach-playbook                 write        PASS   PASS     PASS     3/3
upcoming                       read         PASS   PASS     PASS     3/3
upgrade-path                   read         PASS   PASS     FAIL     2/3
which                          read         PASS   PASS     PASS     3/3
workflow                       read         PASS   PASS     PASS     3/3

Path-Param Probes (nested commands with <positional> args):
  PASS categories products-category
  PASS identifiers by-type
  PASS learnings confirm
  PASS learnings forget
  PASS learnings reject
  PASS products product
  PASS products releases product
  PASS products releases product-latest
  PASS profile delete
  PASS profile save
  PASS profile show
  PASS profile use
  PASS tags products

Data Pipeline: SKIP (CLI has no sync command)
Pass Rate: 100% (38/38 passed, 0 critical)
Verdict: PASS

=== validate-narrative ===
OK: 8 narrative commands resolved and full examples passed

=== dogfood ===
dogfood: using spec <runstate>/slot-11-86b194bf/runs/20261205-043849-fa0450d6/working/endoflife-pp-cli/spec.yaml (bundled)
dogfood: caller --spec=<runstate>/slot-11-86b194bf/runs/20261205-043849-fa0450d6/research/endoflife-spec.yml overridden by bundled <runstate>/slot-11-86b194bf/runs/20261205-043849-fa0450d6/working/endoflife-pp-cli/spec.yaml
warning: skipping GET "/": could not derive resource name
warning: skipping GET "/": could not derive resource name
warning: skipping GET "/": could not derive resource name
warning: skipping GET "/": could not derive resource name
warning: skipping GET "/": could not derive resource name
Dogfood Report: endoflife-pp-cli
================================

Path Validity:     2/2 valid (PASS)

Auth Protocol:     MATCH
  Generated: Uses "unknown" prefix
  Detail: no bot/bearer/basic scheme detected

OAuth Scope Cover: 0/0 endpoints covered (SKIP)
  Detail: no OAuth-scoped endpoints in spec

Dead Flags:        1 dead (WARN)
  - maxAge (declared, never read)

Dead Functions:    3 dead (WARN)
  - hasChangedLocalFlags (defined, never called)
  - requiredInputWaived (defined, never called)
  - retainCLIQueryParams (defined, never called)

Data Pipeline:     PARTIAL
  Sync: SKIP (no sync command)
  Search: uses generic Search only or direct SQL
  Domain tables: 4

Examples:          10/10 commands have examples (PASS)

Novel Features:    6/6 survived (PASS)

MCP Surface:       PASS (MCP surface mirrors the Cobra tree at runtime)

Verdict: WARN
  - 1 dead flags found
  - 3 dead helper functions found

=== workflow-verify ===
Workflow Verification: endoflife-pp-cli
================================

Overall Verdict: workflow-pass
  - no workflow manifest found, skipping

=== apify-audit ===
Apify Actor Audit
=================

No Apify actor references found.

Verdict: pass
  - no Apify actor references found, skipping

=== verify-skill ===
=== endoflife-pp-cli ===
  ✓ All checks passed (flag-names, flag-commands, positional-args, shell-var-quotes, unknown-command)
  ✓ canonical-sections passed

=== scorecard ===
Quality Scorecard: endoflife

  Output Modes         10/10
  Auth                 10/10
  Error Handling       8/10
  Terminal UX          10/10
  README               10/10
  Doctor               10/10
  Agent Native         10/10
  MCP Quality          9/10
  MCP Desc Quality     7/10
  MCP Token Efficiency 10/10
  MCP Remote Transport 10/10
  MCP Tool Design      N/A
  MCP Surface Strategy N/A
  Local Cache          10/10
  Cache Freshness      3/10
  Breadth              9/10
  Vision               7/10
  Workflows            10/10
  Insight              10/10
  Agent Workflow       9/10

  Domain Correctness
  Path Validity           10/10
  Auth Protocol           N/A
  Data Pipeline Integrity 7/10
  Sync Correctness        8/10
  Live API Verification   N/A
  Type Fidelity           5/5
  Dead Code               2/5

  Total: 85/100 - Grade A
  Denominator: infrastructure 180, domain 40
  Note: omitted from denominator: mcp_tool_design, mcp_surface_strategy, auth_protocol, live_api_verification

Sample Output Probe (live command sample)
  Binary refresh: fresh (staged binary is newer than Go sources)
  Review: pass
  Passed: 6/6  (100% pass rate, 0 skipped)

Gaps:
  - MCP: 11 tools (11 public, 0 auth-required) — readiness: full

Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         9.357s
  validate-narrative  PASS    0         853ms
  dogfood           PASS    0         6.644s
  workflow-verify   PASS    0         42ms
  apify-audit       PASS    0         125ms
  verify-skill      PASS    0         20.731s
  scorecard         PASS    0         3.104s

Verdict: PASS (7/7 legs passed)
