# yir-pp-cli shipcheck

## Loop 1

Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         17.704s
  validate-narrative  FAIL    1         258ms
  dogfood           PASS    0         2.915s
  workflow-verify   PASS    0         32ms
  apify-audit       PASS    0         43ms
  verify-skill      FAIL    1         5.826s
  scorecard         PASS    0         3.852s

Verdict: FAIL (2/7 legs failed)

Top blockers:
- validate-narrative: run recipe failed with unknown flag --param and upload reported missing. Cause: build/stage/bin/yir-pp-cli was the binary from the first generate, older than the hand-written commands; scorecard rebuilt it only after validate-narrative ran.
- verify-skill: README troubleshoot line for HTTP 402 mentioned --max-cost next to balance, read as a balance flag.

Fixes applied:
- Rebuilt build/stage/bin before rerunning.
- Troubleshoot text now reads: Check the wallet with yir-pp-cli balance and top up in the Yir Console. (research.json, README.md)

## Loop 2

Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         4.173s
  validate-narrative  PASS    0         223ms
  dogfood           PASS    0         4.349s
  workflow-verify   PASS    0         35ms
  apify-audit       PASS    0         50ms
  verify-skill      PASS    0         5.738s
  scorecard         PASS    0         2.714s

Verdict: PASS (7/7 legs passed)

  Dead Code               4/5

  Total: 91/100 - Grade A
  Denominator: infrastructure 190, domain 50
  Note: omitted from denominator: mcp_surface_strategy, live_api_verification

Sample Output Probe (live command sample)
  Binary refresh: fresh (staged binary is newer than Go sources)
  Review: pass
  Passed: 2/2  (100% pass rate, 1 skipped)

Gaps:
  - MCP: 19 tools (0 public, 19 auth-required) — readiness: full

Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED

verify pass rate: 100% (51/51) before and after.
scorecard: 91/100 Grade A before and after.
dogfood WARN item: 1 dead generated helper (retainCLIQueryParams), generator-owned.

Behavioral spot checks (live, by hand):
- shop ranked prodia/flux-fast-schnell 0.003 < alibaba/z-image-turbo 0.005 < openai/gpt-image-2 0.0075 (official 0.05268); an unknown model came last with YIR_INVALID_REQUEST.
- run on prodia/flux-fast-schnell: quoted 0.003, max_cost 0.003, succeeded via fal, 1 jpeg + sidecar saved, ledger row recorded.
- wait on that job: succeeded, exit 0; download re-saved the file; wait on an unknown id: HTTP 404 YIR_JOB_NOT_FOUND, exit 3.

Final recommendation: ship
