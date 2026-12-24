Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# chembl-pp-cli build log

## Built
- Priority 0/1: generator-emitted endpoint mirrors for 31 ChEMBL resources (69 GET endpoints: list with curated Django filters, get, search, set), local store/sync/search framework, offset pagination via page_meta, `Accept: application/json` header.
- Priority 2 (hand-code, all `// pp:data-source live`):
  1. `molecule profile` - molecule card + mechanisms + indications + warnings + top targets (parent-molecule joins).
  2. `molecule targets` - per-target pChEMBL rollup with selectivity gap; scan cap `--max-scan-pages`, `scanned_activities` in output.
  3. `target ligands` - best pChEMBL per molecule, joined via molecule/set in batches of 50; gene/UniProt resolution.
  4. `lookup resolve` - ChEMBL ID / InChIKey / UniProt / name routing.
  5. `target drugs` - mechanism records joined with phase and first approval.
  6. `drug for-indication` - EFO/MeSH match collapsed per parent drug, names + mechanisms joined.
  7. Absorbed row 24 `molecule druglike` - Lipinski/Veber checks from ChEMBL properties.
- Shared helpers in internal/cli/chembl_shared.go; unit tests in internal/cli/chembl_logic_test.go (rollup, dedup, collapse, druglike, input classification, sort).

## Deferred / dropped
- `image` endpoint (SVG binary) and `activity_supplementary_data_by_activity`, `document_similarity` omitted: low agent value (prefer deep high-value resources).
- No mutations exist in ChEMBL; nothing dropped for credentials or paid plans.

## Generator limitations found
- `generate --category education` is rejected: internal/categories/categories.go lacks `education` (also `accounting`, `job-boards`) though the public library has those directories. Workaround: `category: education` in the internal YAML spec is accepted.
- Molecule `get` accepts an ID and the API returns objects; the generator warns `atc-class get` rows have no extractable ID field for caching (level5 key), live reads unaffected.
