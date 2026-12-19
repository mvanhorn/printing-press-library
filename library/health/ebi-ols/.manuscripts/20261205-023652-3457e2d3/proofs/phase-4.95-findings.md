# Phase 4.95 local code review (reviewer subagent: correctness, security, maintainability)
Fixed:
- P1 is-a: API/lookup errors now exit 5, distinct from exit 1 "not under"; typed exit codes 0,1,5 documented.
- P2 definedHere prefix filter removed (dropped Orphanet-style IDs); ontology-scoped search now uses OLS local=true to exclude imported terms.
- P3 resolve replaced_by fallback puts IRIs in iri, empty fields omitted.
- P3 is-a self-match behavior documented in help.
Deferred (documented, not 1-3 file bugs): per-input timeout budget for very large --file batches; partial-result return when the 300-node walk cap is hit; ambiguity report for bare labels without --ontology; non-"://" IRI schemes (urn:) are single-encoded; ontology-ID vs xref-prefix mismatch (ordo/Orphanet) in map's xref step.
Security: --file is refused from MCP via localPathArgRefusal; no secrets; read-only.
