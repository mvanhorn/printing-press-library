Acceptance Report: ynab
  Level: Full Dogfood (reads and dry-runs only)
  Tests: 99/99 passed, 259 skipped
  Proof-backed: accounts reconcile, plans use
  Fixes applied: 2
    - pp:verified-by-proof annotation on both commands, after real runs in a disposable sandbox
    - seven MCP tool descriptions restored through mcp-descriptions.json before testing
  Printing Press issues: 2
    - mcp-sync dropped the closing clause of one novel-feature rationale in the MCP context
    - mcp-sync takes the context description from the spec, not the research headline
  Gate: PASS
