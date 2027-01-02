# ChEMBL CLI Brief

## API Identity
- Domain: Bioactive drug-like molecules, protein targets, measured bioactivities (IC50/Ki/EC50/pChEMBL), mechanisms of action, drug indications and warnings. EMBL-EBI curated database, ChEMBL_37 (released 2026-05-01): ~2.9M distinct compounds, 24.5M activities, 18.5K targets.
- Users: medicinal chemists, pharmacologists, bioinformaticians, students learning drug discovery, and AI agents answering "what does this compound hit / what drugs hit this target".
- Data profile: read-only, keyless REST (Tastypie). Base https://www.ebi.ac.uk/chembl/api/data. JSON via `Accept: application/json` or `.json` suffix. Collections wrap rows under a plural key plus `page_meta {limit, offset, next, total_count}`. Django-style filters on any field (`field__icontains`, `__gte`, `__in`, `__exact`), `only=` field projection, `order_by=`. Free-text `search?q=` on molecule, target, assay, document, activity, chembl_id_lookup, protein_classification. Chemistry: `similarity/<smiles>/<pct>`, `substructure/<smiles>`. `set/<id;id>` batch fetch. Max limit 1000.
- Homepage: https://www.ebi.ac.uk/chembl/ (evidence: SPORE description at https://www.ebi.ac.uk/chembl/api/data/spore and docs at https://www.ebi.ac.uk/chembl/api/data/docs).
- Data sources: none (single-service CLI).

## Reachability Risk
- Low. Live probes 2026-12-05: molecule/CHEMBL25, search, activity filters, similarity, substructure, status all returned 200. Unknown IDs return 404. No auth. Official Python client (chembl_webresource_client 0.10.9) has no open 403/blocked issues; similarity/substructure can be slow (several seconds).
- Probe-safe endpoint used: GET /status

## Top Workflows
1. Resolve a name to a ChEMBL ID and get the molecule card (structure, properties, max phase, first approval, ATC).
2. "What does this compound hit?" Activities for a molecule ranked by pChEMBL, grouped by target.
3. "What potent compounds hit this target?" Target search (gene symbol / UniProt) then activities filtered by pchembl_value__gte, standard_type.
4. Drug profile: mechanism of action + target, indications (EFO/MeSH, phase), safety warnings, for an approved drug.
5. Chemistry: similarity / substructure search from SMILES; Lipinski / rule-of-5 checks from molecule_properties.

## Table Stakes
- molecule get/search/list with filters; target get/search; activity list with filters; assay, document get/search; mechanism, drug, drug_indication, drug_warning, metabolism lists; similarity and substructure; chembl_id_lookup; status; ATC class; protein classification; organisms; cell lines; batch set fetch.
- Competitors: chembl_webresource_client (official Python), Augmented-Nature/ChEMBL-MCP-Server (27 tools, MCP), cyanheads/chembl-mcp-server (bioactivity ranking, mechanisms, indications).

## Data Layer
- Primary entities: molecules, targets, activities, mechanisms, drug indications, drug warnings.
- Sync cursor: none (snapshot data per ChEMBL release; `status` exposes chembl_db_version to invalidate cache).
- FTS/search: local search over synced molecule names/synonyms and target names.

## Product Thesis
- Name: chembl-pp-cli
- Why it should exist: The official client is Python-only and the MCP servers are thin endpoint mirrors. An agent needs compound/target dossiers in one call (molecule + mechanisms + indications + warnings; target + top potent ligands), consistent pChEMBL ranking, rule-of-five checks, and ID resolution from names, all keyless with JSON output.

## Build Priorities
1. Deep read commands for molecule, target, activity, mechanism, drug, drug-indication, drug-warning, assay, document, similarity, substructure, lookup, status.
2. Compound dossier (`molecule profile`) and target dossier (`target ligands`) composite commands with pChEMBL ranking.
3. Name/gene to ID resolver and rule-of-five / drug-likeness summary from molecule_properties.

## Reachability Gate
- Decision: PASS
- Evidence: GET https://www.ebi.ac.uk/chembl/api/data/status -> 200 (2026-12-05)
