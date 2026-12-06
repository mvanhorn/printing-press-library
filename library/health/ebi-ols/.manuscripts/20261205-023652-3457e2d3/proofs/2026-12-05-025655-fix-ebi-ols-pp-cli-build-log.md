# ebi-ols-pp-cli build log

- Generated from a curated internal YAML spec (23 GET endpoints over OLS4 v1 /api plus /api/v2/stats). Every endpoint is read-only (`mcp:read-only: true`).
- Store ID overrides: ontologies.id_field=ontologyId; terms/properties/individuals id_field=iri.
- Hand edit: internal/cliutil/text.go EscapePathParam double URL-encodes values containing "://" (OLS requires double-encoded IRIs in path segments; single-encoded returns 400). Covers CLI and MCP path substitution.
- Hand edit: internal/cli/sync.go defaultSyncResources limited to ontologies (terms/select/suggest are query-scoped, not bulk syncable; 11M classes).
- Cache freshness disabled (removed spec cache block): auto-refresh tried to sync terms before every read.
- Novel commands (hand-code, all live): resolve, lineage, xrefs, map, is-a, common-ancestor. Shared helpers in internal/cli/ols_terms.go with table tests in ols_terms_test.go.
- Manifest rows: 20 absorbed rows are (generated endpoint) and resolve as typed commands; 6 transcendence rows resolve via --help Usage check.
