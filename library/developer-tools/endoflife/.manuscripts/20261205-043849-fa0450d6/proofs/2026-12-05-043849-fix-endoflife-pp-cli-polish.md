# endoflife-pp-cli polish (Phase 5.5)

Ship recommendation: ship. Further polish recommended: no.

Scorecard 81 -> 81 (85 with bundled spec.yaml), verify 100 -> 100, gosec 1 -> 0 (hand-written), tools-audit 1 -> 0 pending, MCP description quality 7 -> 10.

Fixes applied:
- stack check default --fail-on eol now also fails on extended (past upstream EOL, vendor-only support); verified live nodejs@18 exits 1, --fail-on none exits 0.
- stack_check.go --file open uses filepath.Clean with a narrow documented #nosec G304 (user-chosen input path).
- mcp-descriptions.json overrides for tags_tags, categories_categories, identifiers_types, products_releases_product; mcp-sync applied.

Skipped (retro candidates / structural):
- Dead flag maxAge and dead funcs hasChangedLocalFlags, requiredInputWaived, retainCLIQueryParams in generator-owned root.go/helpers.go.
- 47 gosec findings in generator-emitted files.
- cache_freshness 3/10: structural, CLI reads live /products/full with 5m response cache and has no sync.
- "not cached locally (no extractable ID field)" stderr warning on tags/categories list: generator behavior.
- Unknown pairs fail stack check only when every pair is unknown (exit 3), by design.
