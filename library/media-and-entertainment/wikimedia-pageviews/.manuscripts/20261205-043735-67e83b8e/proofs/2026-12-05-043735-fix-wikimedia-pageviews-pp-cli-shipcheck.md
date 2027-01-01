
=== verify ===

Verification verdict WARN (pass rate 98%, threshold 80%). Running fix loop (max 3 iterations)...

2026/12/05 04:54:31 fix loop: help registration for resource-path:tail requires manual fix
2026/12/05 04:54:31 fix loop: skip help_fail for resource-path:tail: manual registration required
2026/12/05 04:54:31 fix loop: execution failure for top-history requires manual fix
2026/12/05 04:54:31 fix loop: skip exec_fail for top-history: manual execution fix required
Runtime Verification: <runstate>/slot-03-0eab609a/runs/20261205-043735-67e83b8e/working/wikimedia-pageviews-pp-cli/wikimedia-pageviews-pp-cli
Mode: mock

COMMAND                        KIND         HELP   DRY-RUN  EXEC     SCORE
resource-path:tail             static       FAIL   FAIL     FAIL     0/3
agent-context                  write        PASS   PASS     PASS     3/3
api                            local        PASS   PASS     PASS     3/3
attention-gap                  write        PASS   PASS     PASS     3/3
breakdown                      write        PASS   PASS     PASS     3/3
bytes-difference               read         PASS   PASS     PASS     3/3
compare                        write        PASS   PASS     PASS     3/3
doctor                         local        PASS   PASS     PASS     3/3
edited-pages                   read         PASS   PASS     PASS     3/3
editors                        read         PASS   PASS     PASS     3/3
edits                          read         PASS   PASS     PASS     3/3
feedback                       write        PASS   PASS     PASS     3/3
health-report                  write        PASS   PASS     PASS     3/3
learnings                      read         PASS   PASS     PASS     3/3
legacy                         read         PASS   PASS     PASS     3/3
local-data                     write        PASS   PASS     PASS     3/3
mediarequests                  read         PASS   PASS     PASS     3/3
pageviews                      read         PASS   PASS     PASS     3/3
playbook                       write        PASS   PASS     PASS     3/3
profile                        write        PASS   PASS     PASS     3/3
recall                         read         PASS   PASS     PASS     3/3
registered-users               read         PASS   PASS     PASS     3/3
spikes                         write        PASS   PASS     PASS     3/3
summary                        write        PASS   PASS     PASS     3/3
teach                          write        PASS   PASS     PASS     3/3
teach-lookup                   write        PASS   PASS     PASS     3/3
teach-pattern                  write        PASS   PASS     PASS     3/3
teach-playbook                 write        PASS   PASS     PASS     3/3
top-history                    read         PASS   PASS     FAIL     2/3
trending                       read         PASS   PASS     PASS     3/3
unique-devices                 read         PASS   PASS     PASS     3/3
which                          read         PASS   PASS     PASS     3/3
workflow                       read         PASS   PASS     PASS     3/3

Path-Param Probes (nested commands with <positional> args):
  PASS bytes-difference absolute-aggregate
  PASS bytes-difference absolute-per-page
  PASS bytes-difference net-aggregate
  PASS bytes-difference net-per-page
  PASS edited-pages aggregate
  PASS edited-pages new
  PASS edited-pages top-by-absolute-bytes-difference
  PASS edited-pages top-by-edits
  PASS edited-pages top-by-net-bytes-difference
  PASS editors aggregate
  PASS editors top-by-absolute-bytes-difference
  PASS editors top-by-edits
  PASS editors top-by-net-bytes-difference
  PASS edits aggregate
  PASS edits per-page
  PASS learnings confirm
  PASS learnings forget
  PASS learnings reject
  PASS mediarequests per-file
  PASS pageviews aggregate
  PASS pageviews per-article
  PASS pageviews top
  PASS pageviews top-by-country
  PASS pageviews top-per-country
  PASS profile delete
  PASS profile save
  PASS profile show
  PASS profile use

Data Pipeline: SKIP (CLI has no sync command)
Pass Rate: 98% (60/61 passed, 1 critical)
Verdict: WARN

Fix Loop: 1 iterations, improved: false
  Iteration 1: 98% -> 98% (+0%), 2 fixes applied

=== validate-narrative ===
OK: 8 narrative commands resolved and full examples passed

=== dogfood ===
dogfood: using spec <runstate>/slot-03-0eab609a/runs/20261205-043735-67e83b8e/working/wikimedia-pageviews-pp-cli/spec.yaml (bundled)
dogfood: caller --spec=<runstate>/slot-03-0eab609a/runs/20261205-043735-67e83b8e/research/wikimedia-pageviews-spec.yaml overridden by bundled <runstate>/slot-03-0eab609a/runs/20261205-043735-67e83b8e/working/wikimedia-pageviews-pp-cli/spec.yaml
dogfood: synced internal/cli/which.go (whichIndex) from novel_features_built
Dogfood Report: wikimedia-pageviews-pp-cli
================================

Path Validity:     0/0 valid (SKIP)
  Detail: internal-yaml spec: paths validated at parse time

Auth Protocol:     MATCH
  Generated: Uses "unknown" prefix
  Detail: no bot/bearer/basic scheme detected

OAuth Scope Cover: 0/0 endpoints covered (SKIP)
  Detail: no OAuth-scoped endpoints in spec

Dead Flags:        1 dead (WARN)
  - maxAge (declared, never read)

Dead Functions:    1 dead (WARN)
  - retainCLIQueryParams (defined, never called)

Data Pipeline:     PARTIAL
  Sync: SKIP (no sync command)
  Search: uses generic Search only or direct SQL
  Domain tables: 4

Examples:          10/10 commands have examples (PASS)

Novel Features:    7/7 survived (PASS)

MCP Surface:       PASS (MCP surface mirrors the Cobra tree at runtime)

Verdict: WARN
  - 1 dead flags found
  - 1 dead helper functions found

=== workflow-verify ===
Workflow Verification: wikimedia-pageviews-pp-cli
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
=== wikimedia-pageviews-pp-cli ===
  ✓ All checks passed (flag-names, flag-commands, positional-args, shell-var-quotes, unknown-command)
  ✓ canonical-sections passed

=== scorecard ===
Quality Scorecard: wikimedia-pageviews

  Output Modes         10/10
  Auth                 10/10
  Error Handling       8/10
  Terminal UX          10/10
  README               10/10
  Doctor               10/10
  Agent Native         10/10
  MCP Quality          7/10
  MCP Desc Quality     10/10
  MCP Token Efficiency 7/10
  MCP Remote Transport 10/10
  MCP Tool Design      N/A
  MCP Surface Strategy N/A
  Local Cache          10/10
  Cache Freshness      3/10
  Breadth              10/10
  Vision               7/10
  Workflows            10/10
  Insight              10/10
  Agent Workflow       9/10

  Domain Correctness
  Path Validity           9/10
  Auth Protocol           N/A
  Data Pipeline Integrity 7/10
  Sync Correctness        10/10
  Live API Verification   N/A
  Type Fidelity           5/5
  Dead Code               4/5

  Total: 87/100 - Grade A
  Denominator: infrastructure 180, domain 40
  Note: omitted from denominator: mcp_tool_design, mcp_surface_strategy, auth_protocol, live_api_verification

Sample Output Probe (live command sample)
  Binary refresh: rebuilt (staged binary was older than Go sources)
  Review: pass
  Passed: 7/7  (100% pass rate, 0 skipped)

Gaps:
  - MCP: 26 tools (26 public, 0 auth-required) — readiness: full

Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         20.595s
  validate-narrative  PASS    0         543ms
  dogfood           PASS    0         6.731s
  workflow-verify   PASS    0         40ms
  apify-audit       PASS    0         97ms
  verify-skill      PASS    0         8.935s
  scorecard         PASS    0         13.302s

Verdict: PASS (7/7 legs passed)
