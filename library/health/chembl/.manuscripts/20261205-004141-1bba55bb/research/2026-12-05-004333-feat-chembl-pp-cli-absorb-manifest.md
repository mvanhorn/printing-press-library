# ChEMBL CLI Absorb Manifest

Accepted under lane policy rev 2: agent decision under overnight batch authorization (2026-12-05). Read-only commands only; nothing requires keys or paid plans, so nothing dropped for that reason. No stubs.

Sources: chembl_webresource_client (official Python, PyPI 0.10.9), Augmented-Nature/ChEMBL-MCP-Server (89 stars, 27 tools), cyanheads/chembl-mcp-server, ChEMBL SPORE (101 GET methods).

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Compound search by name/synonym | Augmented-Nature search_compounds; webresource_client molecule.search | (generated endpoint) molecule search | --json/--select, offline cache |
| 2 | Compound detail by ChEMBL ID | Augmented-Nature get_compound_info | (generated endpoint) molecule get | --select dotted paths for properties |
| 3 | Molecule filtered list (max_phase, mw, ro5, name contains) | webresource_client molecule.filter | (generated endpoint) molecule list | typed filter flags + --param escape hatch |
| 4 | Batch compound fetch | Augmented-Nature batch_compound_lookup | (generated endpoint) molecule set | semicolon list in one call |
| 5 | Similarity search (Tanimoto) | Augmented-Nature search_similar_compounds | (generated endpoint) similarity | threshold flag, limit |
| 6 | Substructure search | Augmented-Nature substructure_search | (generated endpoint) substructure | limit, --select |
| 7 | Target search (name/gene) | Augmented-Nature search_targets | (generated endpoint) target search | organism/type filters |
| 8 | Target detail | Augmented-Nature get_target_info | (generated endpoint) target get | components, synonyms |
| 9 | Target by UniProt accession | Augmented-Nature search_by_uniprot | (generated endpoint) target list | --accession filter |
| 10 | Bioactivity search with filters | Augmented-Nature search_activities; cyanheads chembl_get_bioactivities | (generated endpoint) activity list | pchembl/type/target/molecule filters, only= projection |
| 11 | Activity free-text search | webresource_client activity.search | (generated endpoint) activity search | |
| 12 | Assay detail/search | Augmented-Nature get_assay_info | (generated endpoint) assay get / assay search / assay list | |
| 13 | Mechanism of action | Augmented-Nature get_mechanism_of_action | (generated endpoint) mechanism list | filter by molecule/target |
| 14 | Approved drugs / development status | Augmented-Nature search_drugs; cyanheads chembl_search_drugs | (generated endpoint) drug list / drug get | max_phase, first_approval filters |
| 15 | Therapeutic indications | Augmented-Nature search_by_indication | (generated endpoint) drug-indication list | EFO/MeSH filters |
| 16 | Drug safety warnings | webresource_client drug_warning | (generated endpoint) drug-warning list | |
| 17 | Metabolism records | webresource_client metabolism | (generated endpoint) metabolism list | |
| 18 | Documents / literature | cyanheads chembl_get_documents | (generated endpoint) document get / document search | |
| 19 | ChEMBL ID resolution | webresource_client chembl_id_lookup | (generated endpoint) lookup get / lookup search | entity type resolution |
| 20 | ATC classification | webresource_client atc_class | (generated endpoint) atc-class list / atc-class get | |
| 21 | Protein classification | webresource_client protein_classification | (generated endpoint) protein-class search | |
| 22 | DB release status | webresource_client status | (generated endpoint) status get | version for cache invalidation |
| 23 | Cell lines, tissues, organisms, binding sites, biotherapeutics, compound structural alerts, drug forms, target components/relations, sources, go_slim, xref sources, releases, compound records (document_similarity, activity_supplementary_data and image intentionally left out) | webresource_client (all resources) | (generated endpoint) one get/list per resource | core read resources; 3 low-value SPORE resources left out |
| 24 | Drug-likeness / Lipinski | Augmented-Nature assess_drug_likeness | chembl-pp-cli molecule druglike | computed from molecule_properties, no LLM |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Compound dossier (10/10) | molecule profile | hand-code | Joins molecule, mechanism, drug_indication, drug_warning and ranked activities+target set in one call | Use this command for a full one-page summary of a single compound. Do NOT use it for a complete ranked target list; use 'molecule targets' instead. |
| 2 | Per-target activity rollup (10/10) | molecule targets | hand-code | Collapses many activity rows to one row per target with best/median pChEMBL, n, types, selectivity gap, joined target names | Use this command to list every target a given compound is active on. Do NOT use it to find compounds for a target; use 'target ligands' instead. |
| 3 | Potent ligands for a target (10/10) | target ligands | hand-code | Best pChEMBL per molecule for a target, joined with molecule name, phase and key properties | Use this command to find the most potent measured compounds for a target. Do NOT use it for approved drugs by mechanism; use 'target drugs' instead. |
| 4 | Universal ID resolver (8/10) | lookup resolve | hand-code | Detects ChEMBL ID / InChIKey / UniProt / free text and routes across four endpoints | Use this command to turn a name, gene, accession or InChIKey into a ChEMBL ID. Do NOT use it for free-text browsing across many hits; use 'lookup search' instead. |
| 5 | Drugs acting on a target (8/10) | target drugs | hand-code | Mechanism records joined with molecule phase and approval year | Use this command for drugs with a curated mechanism on a target. Do NOT use it for measured potency of research compounds; use 'target ligands' instead. |
| 6 | Drugs for an indication (7/10) | drug for-indication | hand-code | Indication rows collapsed per drug and joined with names and mechanisms | Use this command to list drugs for a disease. Do NOT use it to find drugs for a protein target; use 'target drugs' instead. |

Hand-code commitment: 7 commands (6 transcendence + absorbed row 24 `molecule druglike`). Spec-emitted: all endpoint mirrors.
Killed candidates and customer model: see the novel-features-brainstorm.md audit file.
