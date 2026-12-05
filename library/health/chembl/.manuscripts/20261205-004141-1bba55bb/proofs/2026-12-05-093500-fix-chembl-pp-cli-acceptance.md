Acceptance Report: chembl
  Level: Full Dogfood (live, no auth needed)
  Tests: 332/332 passed (241 skipped by the runner: commands without --dry-run, search positionals with no happy-args fixture, local-store mutating commands, no-error-path-probe set endpoints)
  Novel features checked: 6/6
  Loop 1: 33/338 failed. Fixes applied: 6
    - CLI fix: pp:happy-args on 11 list commands used a single space-joined string; rewritten to the --flag=value;--flag=value form
    - CLI fix: activity set fixture used a molecule ID (CHEMBL25); now activity ID 31863
    - CLI fix: assay-class list response path was assay_class; ChEMBL returns assay_classifications
    - CLI fix: batch set endpoints and protein-class get marked pp:no-error-path-probe (ChEMBL answers unknown IDs with a not_found list, HTTP 200) and mcp:read-only
    - CLI fix: lookup resolve and drug for-indication now exit 3 (not found) when nothing matches
  Loop 2: 332/332 passed.
  Printing Press issues: 3
    - Generator derives pp:happy-args from a spec example by stripping the command prefix and keeps the remaining flags as one space-joined token, which the live runner passes as a single unknown flag
    - Generator copies the spec example verbatim into set-endpoint fixtures even when the example ID belongs to another resource
    - categories.go lacks education (and accounting, job-boards), so generate --category education is rejected
  Gate: PASS

## Greptile round 1 rerun (after review fixes)
  Fixes: store ID mappings for all 28 synced resources, MCP batch set endpoints as reads, druglike unknown verdicts for null properties, molecule profile top_targets_scan partial metadata.
  Full live dogfood rerun: PASS 332/332. Acceptance marker re-minted and synced to embedded and archived copies.
