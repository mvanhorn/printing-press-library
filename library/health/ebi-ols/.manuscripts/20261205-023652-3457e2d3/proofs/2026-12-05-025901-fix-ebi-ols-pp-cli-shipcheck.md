
=== verify ===
Runtime Verification: <runstate>/slot-04-fb40d2af/runs/20261205-023652-3457e2d3/working/ebi-ols-pp-cli/ebi-ols-pp-cli
Mode: mock

COMMAND                        KIND         HELP   DRY-RUN  EXEC     SCORE
resource-path:tail             static       PASS   PASS     PASS     3/3
resource-path:export           static       PASS   PASS     PASS     3/3
agent-context                  write        PASS   PASS     PASS     3/3
analytics                      data-layer   PASS   PASS     PASS     3/3
api                            local        PASS   PASS     PASS     3/3
common-ancestor                read         PASS   PASS     FAIL     2/3
doctor                         local        PASS   PASS     PASS     3/3
export                         data-layer   PASS   PASS     PASS     3/3
feedback                       write        PASS   PASS     PASS     3/3
individuals                    read         PASS   PASS     PASS     3/3
is-a                           read         PASS   PASS     FAIL     2/3
learnings                      read         PASS   PASS     PASS     3/3
lineage                        read         PASS   PASS     FAIL     2/3
local-data                     write        PASS   PASS     PASS     3/3
map                            read         PASS   PASS     PASS     3/3
ontologies                     read         PASS   PASS     PASS     3/3
playbook                       write        PASS   PASS     PASS     3/3
profile                        write        PASS   PASS     PASS     3/3
properties                     read         PASS   PASS     PASS     3/3
recall                         read         PASS   PASS     PASS     3/3
resolve                        read         PASS   PASS     PASS     3/3
search                         data-layer   PASS   PASS     PASS     3/3
stats                          read         PASS   PASS     PASS     3/3
sync                           data-layer   PASS   PASS     PASS     3/3
tail                           data-layer   PASS   PASS     PASS     3/3
teach                          write        PASS   PASS     PASS     3/3
teach-lookup                   write        PASS   PASS     PASS     3/3
teach-pattern                  write        PASS   PASS     PASS     3/3
teach-playbook                 write        PASS   PASS     PASS     3/3
terms                          read         PASS   PASS     PASS     3/3
which                          read         PASS   PASS     PASS     3/3
workflow                       read         PASS   PASS     PASS     3/3
xrefs                          read         PASS   PASS     FAIL     2/3

Path-Param Probes (nested commands with <positional> args):
  PASS individuals get
  PASS individuals list
  PASS learnings confirm
  PASS learnings forget
  PASS learnings reject
  PASS ontologies get
  PASS profile delete
  PASS profile save
  PASS profile show
  PASS profile use
  PASS properties get
  PASS properties list
  PASS terms ancestors
  PASS terms children
  PASS terms descendants
  PASS terms get
  PASS terms hierarchical-ancestors
  PASS terms hierarchical-children
  PASS terms hierarchical-descendants
  PASS terms hierarchical-parents
  PASS terms list
  PASS terms parents
  PASS terms roots
  PASS terms search
  PASS terms select
  PASS terms suggest

Data Pipeline: PASS: sync completed (sql unavailable, table validation skipped) [sync --resources ontologies]
Pass Rate: 100% (59/59 passed, 0 critical)
Verdict: PASS

=== validate-narrative ===
OK: 7 narrative commands resolved and full examples passed

=== dogfood ===
dogfood: using spec <runstate>/slot-04-fb40d2af/runs/20261205-023652-3457e2d3/working/ebi-ols-pp-cli/spec.yaml (bundled)
dogfood: caller --spec=<runstate>/slot-04-fb40d2af/runs/20261205-023652-3457e2d3/research/ebi-ols-spec.yaml overridden by bundled <runstate>/slot-04-fb40d2af/runs/20261205-023652-3457e2d3/working/ebi-ols-pp-cli/spec.yaml
Dogfood Report: ebi-ols-pp-cli
================================

Path Validity:     0/0 valid (SKIP)
  Detail: internal-yaml spec: paths validated at parse time

Auth Protocol:     MATCH
  Generated: Uses "unknown" prefix
  Detail: no bot/bearer/basic scheme detected

OAuth Scope Cover: 0/0 endpoints covered (SKIP)
  Detail: no OAuth-scoped endpoints in spec

Dead Flags:        0 dead (PASS)

Dead Functions:    2 dead (WARN)
  - hasChangedLocalFlags (defined, never called)
  - requiredInputWaived (defined, never called)

Data Pipeline:     PARTIAL
  Sync: calls domain-specific Upsert methods (GOOD)
  Search: uses generic Search only or direct SQL
  Domain tables: 4

Examples:          10/10 commands have examples (PASS)

Novel Features:    6/6 survived (PASS)

MCP Surface:       PASS (MCP surface mirrors the Cobra tree at runtime)

Verdict: WARN
  - 2 dead helper functions found

=== workflow-verify ===
Workflow Verification: ebi-ols-pp-cli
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
=== ebi-ols-pp-cli ===
  ✓ All checks passed (flag-names, flag-commands, positional-args, shell-var-quotes, unknown-command)
  ✓ canonical-sections passed

=== scorecard ===
Quality Scorecard: ebi-ols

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
  MCP Tool Design      N/A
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
  Dead Code               3/5

  Total: 94/100 - Grade A
  Denominator: infrastructure 180, domain 40
  Note: omitted from denominator: mcp_tool_design, mcp_surface_strategy, auth_protocol, live_api_verification

Sample Output Probe (live command sample)
  Binary refresh: rebuilt (staged binary was older than Go sources)
  Review: pass
  Passed: 6/6  (100% pass rate, 0 skipped)

Gaps:
  - MCP: 23 tools (23 public, 0 auth-required) — readiness: full

Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         32.79s
  validate-narrative  PASS    0         1.169s
  dogfood           PASS    0         10.95s
  workflow-verify   PASS    0         50ms
  apify-audit       PASS    0         110ms
  verify-skill      PASS    0         49.341s
  scorecard         PASS    0         14.561s

Verdict: PASS (7/7 legs passed)
