# AlphaFold DB CLI Absorb Manifest

Gate decision: Approve (generate now). Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2: read-only commands only; nothing requires paid plans, credentials, or keys, so nothing was dropped. No stubs.

Sources surveyed: Biopython Bio.PDB.alphafold_db, AlphaFoldFetch (affetch, PyPI), Augmented-Nature/AlphaFold-MCP-Server, smaniches/alphafold-sovereign-mcp, google-deepmind/science-skills alphafold-database-fetch-and-analyze, K-Dense-AI/claude-scientific-skills alphafold-database, openai/plugins alphafold-skill.

Reachability note: the API and /files/ host sit behind a WAF that rejects some User-Agents (curl default gets 403 on /files/, very short UAs get 403 on /api/). A descriptive UA such as `alphafold-db-pp-cli/<version>` gets 200 on both. The CLI must send it on every request.

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Get all models for an accession or model ID | Biopython alphafold_db.get_predictions; Augmented-Nature MCP get_structure | (generated endpoint) prediction get | --json/--select, isoforms preserved, typed exit codes, cache |
| 2 | Include complex models | AFDB API include_complexes | (behavior in alphafold-db-pp-cli prediction get) --include-complexes flag | flag passthrough |
| 3 | Complex details | AFDB API /complex | (generated endpoint) complex get | clean 404 -> not-found exit |
| 4 | UniProt 3D-Beacons summary | AFDB API /uniprot/summary; MCP | (generated endpoint) uniprot summary | compact |
| 5 | Sequence summary by sequence or md5 | AFDB API /sequence/summary | (generated endpoint) sequence summary | --type sequence|md5 |
| 6 | AlphaMissense annotations | AFDB API /annotations; K-Dense skill | (generated endpoint) annotations get | --select residues |
| 7 | Download model files (cif/pdb/bcif/pae) | AlphaFoldFetch affetch; Biopython download_cif_for; DeepMind skill | alphafold-db-pp-cli download | explicit UA (default curl UA gets 403), versioned names, --dry-run |
| 8 | Batch over accession list / FASTA ids | AlphaFoldFetch | alphafold-db-pp-cli batch | stdin/file, missing-model report, TSV/JSON |
| 9 | File URL listing | DeepMind skill, OpenAI alphafold-skill | alphafold-db-pp-cli files | one row per file kind, versioned |
| 10 | Confidence summary (mean pLDDT, bands) | K-Dense skill, MCP get_confidence | alphafold-db-pp-cli confidence | distinguishes missing vs zero |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|------------------|
| 1 | Low-confidence regions | regions <acc> [--below 70] [--min-length 5] [--format ranges\|pymol\|chimerax] | 10/10 | hand-code | Fetches per-residue confidence JSON (residueNumber/confidenceScore/confidenceCategory) and run-length-encodes residues by threshold into segments and selection strings | Brief workflow 4; DeepMind and K-Dense skills emit raw arrays | Use this command to find WHERE confidence is low along the chain. Do NOT use it for whole-model mean pLDDT or band fractions; use 'confidence' instead. |
| 2 | AlphaMissense variant lookup | missense <acc> <G250E\|250> | 9/10 | hand-code | Reads the model's AlphaMissense aa-substitutions CSV (protein_variant, am_pathogenicity, am_class) for a substitution or all 19 at a position, joined with that residue's pLDDT | Brief workflow 5; K-Dense skill AlphaMissense fetch | Use this command for a specific variant or residue position. Do NOT use it to rank a whole protein's positions; use 'hotspots' instead. |
| 3 | Model version check | version-check <acc...> [--file list] [--pin 4] | 9/10 | hand-code | Calls /prediction per accession, compares latestVersion/allVersions with --pin, reports current/behind/missing plus version-correct file names | Brief: version bumps v4 -> v6 bite pipelines; incumbents only download | Use this command to detect model-version changes across an accession set. Do NOT use it to fetch models or URLs; use 'batch' or 'files' instead. |
| 4 | Inter-region PAE | pae <acc> --between 1-120 200-310 | 8/10 | hand-code | Fetches PAE JSON and computes mean/median/max predicted aligned error over the off-diagonal and within-range blocks | Brief workflow 4 (PAE for domain boundaries); DeepMind/K-Dense skills | none |
| 5 | Confident pathogenic hotspots | hotspots <acc> [--min-plddt 70] [--top 20] | 7/10 | hand-code | Averages AlphaMissense pathogenicity per position from the substitutions CSV, filters by per-residue pLDDT, sorts descending | Variant-analyst persona; no incumbent joins AlphaMissense with confidence | Use this command to rank positions across a whole protein. Do NOT use it for a single known variant; use 'missense' instead. |

Hand-code count: 5 transcendence + 4 absorbed hand-built (download, batch, files, confidence). Spec-emits: 5 endpoint commands.

Rework 11->08 (agent decision under overnight batch authorization, lane policy rev 2): absorbed row 11 originally named framework sync/search, which the generator does not emit because the API has no list endpoint (lookups only). Revised to the read-through cache on prediction (x-resource-id modelEntityId). No other scope change.
Second rework 11->08: the generated read-through store cannot key /prediction rows (warning "no extractable ID field" even with x-resource-id, and local lookups key by accession while rows carry model IDs), so absorbed row 11 is dropped, not stubbed. Generated endpoints are declared x-data-source-strategy: live so they do not pretend to cache. Agent decision under overnight batch authorization, lane policy rev 2.
