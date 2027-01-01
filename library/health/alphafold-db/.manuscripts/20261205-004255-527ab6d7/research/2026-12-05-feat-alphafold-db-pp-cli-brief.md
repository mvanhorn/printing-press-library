# AlphaFold DB CLI Brief

(Brief expanded at phase 08 resume because the prior lane's brief lacked Users / Top Workflows; agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.)

## API Identity
- Domain: AlphaFold Protein Structure Database (EMBL-EBI + Google DeepMind). Predicted 3D structures for ~214M UniProt proteins, keyed by UniProt accession or model ID (AF-<acc>-F1).
- Users:
  - Structural / computational biologists who pull a model (mmCIF/PDB) for a protein of interest before docking, MD, or figure prep, and check pLDDT/PAE before trusting a region.
  - Bioinformaticians running batch pipelines over gene lists (tens to thousands of accessions) who need file URLs, model versions, and confidence fractions in a table, and who get bitten by version bumps (v4 -> v6 file names) and isoform records.
  - Variant-effect / clinical genomics analysts who pull AlphaMissense substitution scores (MUTAGEN annotations, aa-substitutions/hg19/hg38 CSVs) for a gene.
  - Educators and students (library category: education) who look up a protein, read its confidence summary, and open the entry page / PAE image.
  - AI agents (Claude/Codex skills: DeepMind science-skills alphafold-database-fetch-and-analyze, K-Dense claude-scientific-skills alphafold-database, OpenAI plugins alphafold-skill) that need compact JSON instead of 30 KB sequences.
- Data profile: read-only JSON. /prediction returns an array (canonical + isoform models, e.g. Q5VSL9 returns F1 plus -2/-3/-4 isoforms), each with globalMetricValue (mean pLDDT), fractionPlddt{VeryLow,Low,Confident,VeryHigh}, latestVersion/allVersions, file URLs (cif/bcif/pdb/pae json/pae png/plddt json/msa/AlphaMissense csvs), organism, gene, reviewed flags. /uniprot/summary is the 3D-Beacons summary. /annotations returns AlphaMissense per-residue scores. /complex for complex models (404 for most accessions). /sequence/summary by sequence or md5.
- Homepage: https://alphafold.ebi.ac.uk (brand site; API is a subpath of it).
- Data sources: none (single service).

## Reachability Risk
- Low. Keyless, HTTP 200 for Q5VSL9 and P00520. Unknown accession returns 404 `{}` or 400. Static /files/ downloads return 403 for curl's default User-Agent but 200 with any explicit UA, so the CLI must send its own User-Agent.

## Top Workflows
1. Look up an accession: "is there a model for P00520, what's its mean pLDDT, which version is latest, give me the cif URL" (every persona; Biopython alphafold_db.get_predictions, MCP get_structure).
2. Batch a gene list: read accessions from a file/stdin, emit a TSV/JSON of model ID, version, mean pLDDT, very-high fraction, cif URL; flag accessions with no model (bioinformatician pipelines; AlphaFoldFetch `affetch`).
3. Download model files (cif/pdb/bcif/pae) for one or many accessions to a directory with versioned names (AlphaFoldFetch, Biopython download_cif_for).
4. Confidence triage: per-residue pLDDT from the confidence JSON to find low-confidence (disordered) regions before using a region; PAE for domain boundaries (DeepMind skill, K-Dense skill "analyze confidence").
5. AlphaMissense lookup: pathogenicity scores for a residue/substitution (MUTAGEN annotations).

## Table Stakes
- get prediction by accession (all fragments/isoforms), JSON output
- file URL extraction and download (cif, pdb, bcif, PAE json/png, pLDDT json)
- confidence summary (mean pLDDT + bands)
- batch over many accessions
- UniProt 3D-Beacons summary
- AlphaMissense annotations

## Data Layer
- Primary entities: prediction (keyed by modelEntityId + latestVersion), annotation.
- Sync cursor: none (accession lookup only, no list endpoint). Local cache keyed by accession; useful for batch reruns and offline comparison.
- FTS/search: gene, description, organism over cached predictions.

## Product Thesis
- Name: alphafold-db-pp-cli
- Why it should exist: the incumbents are a Python library (Biopython), a download-only tool (AlphaFoldFetch), and MCP servers that dump raw records. A shell/agent CLI that returns compact confidence + URL fields, batches gene lists, and computes per-residue low-confidence regions locally is faster for pipelines and agents.

## Build Priorities
1. prediction get (all isoforms, compact select), uniprot summary, annotations, complex, sequence summary as generated endpoints
2. batch lookup over a list with missing-model reporting
3. files / download with explicit User-Agent and version-correct names
4. confidence regions from the pLDDT JSON
5. AlphaMissense residue lookup
