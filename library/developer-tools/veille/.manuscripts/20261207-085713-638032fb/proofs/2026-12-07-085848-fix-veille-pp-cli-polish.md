# Polish: veille-pp-cli

Run 20261207-085713-638032fb, 2026-12-07. Run before the live gate (phase 18) on purpose, so the user's live run
lands on the final tree and its acceptance marker fingerprint stays valid. Invoked via the printing-press-polish
skill (forked, no --standalone), with constraints: no Veille API calls, no --live-check, no publish, no PR.

```
                    Before    After
  Scorecard:        86/100    87/100   (Dead Code 4/5 -> 5/5)
  Verify:           100%      100%     (38/38, mock)
  Dogfood:          WARN      PASS
  Live matrix:      not_exercised -> not_exercised (user runs it)
  Tools-audit:      0         0 pending
  PII-audit:        1         0 pending (1 accepted)
  go vet:           0         0
  gosec:            0         0 in hand-written code (61 in generated files, retro candidates)
  go test:          1476 passed in 19 packages
```

Fixes applied:
- clean.go: narrow #nosec G304 with reason (--out-dir is user-chosen; file names come from the fixed verdict list).
- root.go: removed the dead persistent --max-age flag (no sync command reads it).
- helpers.go: removed unused retainCLIQueryParams / retainExplicitQueryParams; fixed the stale paginatedGet comment.
- .printing-press-patches/veille-dead-max-age-and-query-helpers.json records both generated-file edits.
- mcp-descriptions.json overrides for usage_usage, stats_stats, veille-jobs_id and vat_rates (real return fields
  from spec.json); mcp-sync run.
- PII: the vendor's OpenAPI example address in the research brief accepted as api_provider_data.
- Rebuilt ./veille-pp-cli, build/stage/bin/veille-pp-cli and build/stage/bin/veille-pp-mcp.

Before polish, /simplify (phase 17 post-fix step) applied: shared fanOutRun.answered, runPool in signup, one row
build in spend, replacePathParam for the job path, package-level VAT/IBAN separator replacer, dead checkKind.What and
requestRow.At removed, usage lookups through one helper, kyb row numbers from table lines. Skipped as behavior or
scope changes: single JSON decode per answer, SELECT 1 existence lookups, no-cache client for fan-out commands,
parallel usage/stats fetch in preflight, segment-based JSON paths, kindForEndpoint via kindForPath, a stored price
column, one shared all-failed rule.

Skipped by polish: live matrix and the 4.85 sub-skill (both would call the live API); structural scorecard
dimensions (Cache Freshness 3/10 and Data Pipeline 7/10 without sync; MCP Token Efficiency 7/10 and Vision 7/10 for
an 11-tool API).

Shipcheck after polish: PASS 7/7 legs, scorecard 87/100 Grade A.

ship_recommendation: ship (pending the live gate)
