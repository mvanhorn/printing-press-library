# quickgo-pp-cli build log

- Spec: official QuickGO Swagger 2.0 (ontology 39 paths, geneproduct 3 paths) merged with hand-authored annotation search/stats/coterms (annotation api.json serves an empty body). PNG chart endpoints dropped. x-pp-resource + clean operationIds give `go`, `eco`, `ae`, `geneproduct`, `annotation` resources.
- Hand-written (all live, read-only): gene profile, gene shared, gene evidence, gene slim, term check, term lineage, term genes, annotation download (GAF/GPAD/TSV text via Accept header). Shared helpers in internal/cli/quickgo_novel.go (paged annotation search capped by --max and to one page under dogfood, batched GO term name resolution).
- Static reference data: goslim_generic ID list (GO release 2026-07-26) and four ECO root IDs, both marked pp:novel-static-reference.
- Per-row check: all 7 transcendence commands and `annotation download` resolve as `<path> [flags]`.
- dogfood structural: verdict PASS, novel_features_check planned 7 found 7.
- Live spot checks (P04637, GO:0006915, GO:0000004/GO:0000108/GO:0000005/GO:9999999) returned correct shapes.
