### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Compound search by name/synonym | Augmented-Nature search_compounds; webresource_client molecule.search | (generated endpoint) molecule search | --json/--select, offline cache |
| 2 | Compound detail by ChEMBL ID | Augmented-Nature get_compound_info | (generated endpoint) molecule get | --select dotted paths for properties |
| 3 | Molecule filtered list (max_phase, mw, ro5, name contains) | webresource_client molecule.filter | (generated endpoint) molecule list | typed filter flags + --param escape hatch |
| 4 | Batch compound fetch | Augmented-Nature batch_compound_lookup | (generated endpoint) molecule set | semicolon list in one call |
| 5 | Similarity search (Tanimoto) | Augmented-Nature search_similar_compounds | (generated endpoint) similarity get | threshold flag, limit |
| 6 | Substructure search | Augmented-Nature substructure_search | (generated endpoint) substructure get | limit, --select |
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
| 23 | Cell lines, tissues, organisms, binding sites, biotherapeutics, compound structural alerts, drug forms, target components/relations, sources, go_slim, xref sources, releases, document similarity, compound records, activity supplementary data | webresource_client (all resources) | (generated endpoint) one get/list per resource | full SPORE coverage of read resources |
| 24 | Drug-likeness / Lipinski | Augmented-Nature assess_drug_likeness | chembl-pp-cli molecule druglike | computed from molecule_properties, no LLM |
