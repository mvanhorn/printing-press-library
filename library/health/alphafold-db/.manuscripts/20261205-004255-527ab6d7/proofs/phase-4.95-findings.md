# Phase 4.95 local code review: alphafold-db-pp-cli

Reviewer: independent subagent (read-only), confirmed items 1-5 against a built binary and a local mock server.
Decision record: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.

| # | Severity | File | Finding | Outcome |
|---|----------|------|---------|---------|
| 1 | high | afdb_lookup.go readAccessionList | bare FASTA header `>` panicked (index out of range) | fixed: empty header skipped; test added |
| 2 | high | afdb.go fetchFile | file fetches ignored ALPHAFOLD_DB_BASE_URL, so verify/mock runs reached the real host | fixed: resolveFileURL validates the AlphaFold host and rewrites to the configured origin; test added |
| 3 | high | afdb_lookup.go download | file name kept the URL query string | fixed: safeFileName uses url.Path base + strict charset; atomic temp+rename write; test added |
| 4 | medium | pae.go | zero off-diagonal pairs reported "confident" | fixed: usage error (exit 2); inter-mean now from raw sums |
| 5 | medium | afdb_lookup.go --file | gene symbols in CSV treated as accessions | fixed: strict UniProt/AF regex for file tokens; test added |
| 6 | low | batch, version-check | exit 0 when every lookup failed | fixed: apiErr (exit 5) when all fail; partial failures stay exit 0 with warning |
| 7 | low | afdb.go fetchFile | TLS flags ignored; silent truncation at 512 MB | fixed: applyTLSFlags; oversize returns error |
| 8 | low | missense.go | silent pLDDT parse failure; position letter ignored | fixed: stderr warning; reference letter validated (A315 on T315 -> exit 2 with hint) |
| 9 | low | version_check.go | pinned_cif_file named nonexistent files; uncounted statuses | fixed: only for current/behind; new `other` counter |

Live spot checks after fixes (real API): pae 5-5/5-5 exit 2; missense P00519 A315 exit 2 hint "try T315"; missense P00519 T315 exit 0 (T315I 0.9991); download Q5VSL9 wrote AF-Q5VSL9-F1-model_v6.cif (776095 bytes); version-check --pin 4 reports behind with pinned_cif_file.
go vet ./... clean; go test ./... 1355 passed.
