# Polish: osrm-pp-cli

Result: ship. Scorecard 85 -> 86. Verify 96.9% (1 critical) -> 100% (0 critical). Dogfood WARN (1 dead flag, 3 dead functions) -> WARN (1 dead flag). go vet, gosec on hand-written code, verify-skill, tools-audit, pii-audit and workflow-verify all clean.

Fixes applied:
- Removed the generated tail command (tail.go and its root.go registration). OSRM has no tailable resources, and verify scored resource-path:tail as critical.
- Removed the dead helpers requiredInputWaived, hasChangedLocalFlags, retainCLIQueryParams and the now-orphaned retainExplicitQueryParams from internal/cli/helpers.go.
- Ran gofmt across the tree (which.go comment alignment).

Skipped, generator-owned:
- --max-age is reported as a dead flag. It is a no-op without a sync command.
- gosec reports 48 raw findings, all in generator-emitted files.
- MCP dimensions score 7/10 and Cache Freshness scores 3/10. Both reflect a small, stateless routing API.

Output review: pass, no findings. All five novel commands were sampled live.
