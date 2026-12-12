Manifest transcendence rows: 5 planned, 5 built. Phase 3 will not pass until all 5 ship.

# monarch-initiative-pp-cli build log

- Priority 0: generator data layer (sync/search/sql) emitted from spec; KG is versioned reference data, no cache block enabled (live reads are cheap and authoritative).
- Priority 1: all 14 GET endpoint families emitted as typed commands (entity, entity association-table/summary/grids, association, terms search/autocomplete, histopheno, mappings, semsim compare/search/autocomplete, annotate, ground, entity-grid, pathograph, releases, sources, monarch-initiative-version). POST compute twins dropped (read-only lane policy; GET equivalents exist). MCP server binary mirrors every read command.
- Priority 2 (hand-code, internal/cli/monarch_kg.go shared helpers + one file per command):
  - differential: semsim search + per-candidate causal genes (direct) + per-term best matches; --from-text grounds via annotate/entities; obsolete candidates filtered by default.
  - dossier: autocomplete resolve + entity + causal genes + phenotypes (frequency-sorted) + histopheno; gene and phenotype entities get category-appropriate sections.
  - explain-match: disease phenotypes (direct, frequency-sorted, capped 200) + semsim compare; exact/related/weak verdicts with --min-score; missing features list; --patient accepts a disease CURIE.
  - gene-panel: causal (+correlated) genes per disease, deduped, sorted by disease count; CSV flattens arrays.
  - crosswalk: SSSOM mappings per ID, --to prefix filter with ORPHA alias, ok/unmapped/one-to-many/invalid-id status.
- Tests: monarch_kg_test.go (splitTerms, looksLikeCURIE, frequencyRank, normalizeSemsimGroup, buildGenePanel, classifyCrosswalk, normalizeCrosswalkInput).
- Live spot checks: differential (Marfan-like HPO set -> ectopia lentis 1/FBN1 top), dossier MONDO:0007947 + HGNC:3603 + name resolution, explain-match HPO and disease-vs-disease, gene-panel MONDO:0007947+MONDO:0007525, crosswalk MONDO->OMIM, OMIM/ORPHA->MONDO.
- validate_gate_failure cleared from .printing-press.json: recorded by a generate whose go-test gate hit TestPlatformRateLimitRetriesSafeRequestAndRecordsMetadata timing out at load avg ~150; full go test ./... on the final tree passes (rc=0, 2026-12-05T12:51:17Z).
