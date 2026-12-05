## Customer model

Persona 1: Priya, medicinal chemist at a small biotech (hit-to-lead stage)

Today (without this CLI): Priya has a hit compound and wants to know what it, and anything that looks like it, binds. She opens the ChEMBL web UI and pastes a SMILES or name. She opens the compound report card, clicks through to the bioactivity table, exports a CSV and sorts it by pChEMBL in Excel. Then she repeats this for each analog.

Weekly ritual: Several times a week she checks a lead or competitor compound. She asks what it hits, how potent it is on each target, whether it has reached the clinic, and whether it has known safety warnings. Mechanism, indication and warning data each sit on a separate page or tab.

Frustration: Answering "what does this compound hit, ranked by potency, one row per target" takes 4-5 clicks plus a spreadsheet pivot. The raw activity export has many rows per target, mixed standard_types and duplicate measurements, so she has to collapse it by hand every time.

Persona 2: Marcus, computational pharmacologist / bioinformatician at an academic lab

Today (without this CLI): Marcus writes Python against chembl_webresource_client. For each target he resolves a gene symbol or UniProt accession to a target ChEMBL ID, pulls activities with pchembl_value__gte, dedupes by molecule and joins molecule names in a second call. These scripts get rewritten in every notebook.

Weekly ritual: For a gene list from an omics screen he asks: which of these are druggable, which already have approved drugs and which have potent tool compounds? He runs this every week as new gene lists come in.

Frustration: Going from a gene symbol to a target ID to approved drugs on that target crosses chembl_id_lookup, target, mechanism and molecule. The official client is Python-only and slow to paginate. Nothing gives him "approved drugs acting on EGFR" as one call that a shell pipeline or agent can use.

Persona 3: Dana, pharmacology graduate student and TA for a drug discovery course

Today (without this CLI): Dana builds problem sets around real drugs: "find all approved drugs for hypertension and their mechanisms" or "compare these kinase inhibitors' targets". She clicks through ChEMBL drug, indication and mechanism pages and copies data into slides by hand.

Weekly ritual: Every week she prepares one drug-class or disease case study for section. That means listing drugs for an indication with phase and mechanism, and pulling a one-page dossier per drug.

Frustration: Indication records hold only molecule IDs and EFO terms. To get readable drug names, mechanism and target she has to cross-reference three resources. Students make the same lookup errors because name-to-ID resolution is ambiguous (salts, parent forms, synonyms).

Persona 4: Atlas, an AI research agent run by a biotech analyst

Today (without this CLI): The agent is asked "what does imatinib hit?" or "what potent compounds hit BRD4?". It either calls a thin MCP server and chains 4-6 tool calls, burning context on raw JSON, or it guesses from training data.

Weekly ritual: Dozens of compound and target questions a day, each needing a resolved ID first and then a joined, ranked answer.

Frustration: Each raw endpoint returns 20-field rows with nested properties. Without composite, pre-ranked, deduped output, the agent runs out of budget or misreads pChEMBL across mixed assay types.

## Candidates (pre-cut)

| # | Name | Command | Description | Persona | Source | Kill/keep checks | Long Description |
|---|------|---------|-------------|---------|--------|------------------|------------------|
| 1 | Compound dossier | `molecule profile <id\|name>` | One call returns the molecule card (properties, max_phase, first_approval, ATC) plus mechanisms, indications (phase, EFO), warnings and top-5 targets by best pChEMBL | Priya, Dana, Atlas | (a) | Pass: live join of molecule, mechanism, drug_indication, drug_warning, activity; no LLM; keyless | Use this command for a full one-page summary of a single compound. Do NOT use it for a complete ranked target list; use 'molecule targets' instead. |
| 2 | What does this compound hit | `molecule targets <id> [--min-pchembl 6] [--type IC50,Ki]` | Activities for a molecule collapsed to one row per target: best/median pChEMBL, n measurements, standard_types, target name and organism (via target set) | Priya, Atlas | (a)/(b) | Pass: activity list + target set/ batch; deterministic aggregation | Use this command to list every target a given compound is active on. Do NOT use it to find compounds for a target; use 'target ligands' instead. |
| 3 | Potent ligands for a target | `target ligands <target-id\|gene> [--min-pchembl 7] [--type] [--limit]` | Activities for a target filtered by pChEMBL, deduped to the best value per molecule, joined with pref_name, max_phase and key properties via molecule set | Marcus, Atlas | (a)/(b) | Pass: activity list + molecule set/; deterministic | Use this command to find the most potent measured compounds for a target. Do NOT use it for approved drugs by mechanism; use 'target drugs' instead. |
| 4 | Universal resolver | `lookup resolve <term>` | Detects the input type (ChEMBL ID, InChIKey, UniProt accession, SMILES, free name/gene) and returns the best-matching ChEMBL ID(s) with entity type and match reason | Dana, Atlas, Marcus | (a) | Pass: chembl_id_lookup, molecule search / standard_inchi_key filter, target list target_components__accession, target search; regex detection only | Use this command to turn a name, gene, accession or InChIKey into a ChEMBL ID. Do NOT use it for free-text browsing across many hits; use 'lookup search' instead. |
| 5 | Drugs acting on a target | `target drugs <target-id\|gene>` | Mechanism records for the target joined with molecule max_phase, first_approval and action_type: "which approved/clinical drugs act here" | Marcus, Dana | (a)/(c) | Pass: mechanism list target_chembl_id + molecule set/ | Use this command for drugs with a curated mechanism on a target. Do NOT use it for measured potency of research compounds; use 'target ligands' instead. |
| 6 | Drugs for an indication | `drug for-indication "<disease>" [--min-phase 4]` | drug_indication by efo_term/mesh_heading icontains, joined with molecule names, max_phase and mechanism action/target; one row per drug | Dana, Marcus | (a)/(c) | Pass: drug_indication list + molecule set/ + mechanism list molecule_chembl_id__in | Use this command to list drugs for a disease. Do NOT use it to find drugs for a protein target; use 'target drugs' instead. |
| 7 | Selectivity window | `molecule selectivity <id>` | Best vs second-best target pChEMBL gap and fold-selectivity | Priya | (b) | Pass checks, but it is the same data as #2 | none |
| 8 | Analogs with property deltas | `molecule analogs <id> [--threshold 70]` | Similarity search from the parent's canonical SMILES; each analog shown with MW/alogp/PSA/QED deltas vs the parent and max_phase | Priya | (b) | Pass; similarity endpoint is slow (several seconds) | none |
| 9 | Side-by-side compare | `molecule compare <id> <id>...` | Properties, ro5 violations and phase for N molecules in columns | Dana | (a) | Pass; overlaps absorbed `molecule druglike` + `molecule set` | none |
| 10 | SAR table | `target sar <target-id>` | Ligand activities joined with molecule properties for SAR export | Marcus | (b) | Pass; overlaps #3 | none |
| 11 | Local activity matrix | `activity matrix --targets a,b --molecules ...` | Pivot of synced activities, target x molecule, best pChEMBL | Marcus | (c) | Weak: needs a large local sync of activities; the full DB (24M rows) can't be synced; analytics --group-by covers part of it | none |
| 12 | Release watch | `release check` | Compare the cached chembl_db_version with status and flag a stale local store | Marcus | (b) | Pass; low frequency | none |
| 13 | Paper compounds | `document compounds <doc-id>` | Compounds and targets tested in a paper via activity?document_chembl_id, deduped, with best pChEMBL | Marcus, Dana | (c) | Pass | none |
| 14 | Protein family browse | `target family "<class>"` | protein_classification to targets in that class with ligand counts | Marcus | (b) | Pass; per-target count calls fan out heavily | none |
| 15 | Safety card | `drug safety <id>` | drug_warning + metabolism for a drug | Dana | (a) | Pass; subset of #1 | none |
| 16 | ATC peers | `drug atc-peers <id>` | Other drugs sharing the drug's ATC level-4 code, with phase and mechanism | Dana | (b) | Pass | none |

## Survivors and kills

Cut-pass answers per survivor:

- molecule profile
  - Weekly use: yes, for all four personas.
  - Wrapper vs leverage: leverage. It joins 5 endpoints.
  - Transcendence: no existing tool returns mechanism, indications, warnings and top targets in one call.
  - Sibling kill: absorbs #15 (safety card).
  - Buildability: hand-code.
  - Long Description: valid; it points to the surviving `molecule targets`.
- molecule targets
  - Weekly use: yes (Top Workflow 2).
  - Wrapper vs leverage: leverage. It collapses many rows per target, ranks them and joins target names.
  - Transcendence: no competitor dedupes to one row per target.
  - Sibling kill: absorbs #7 (selectivity as a top-2 gap field in the output).
  - Buildability: hand-code.
  - Long Description: valid; it points to `target ligands`.
- target ligands
  - Weekly use: yes (Top Workflow 3).
  - Wrapper vs leverage: leverage. It dedupes to the best value per molecule and joins molecules.
  - Transcendence: cyanheads ranks raw rows without per-molecule dedup or property join.
  - Sibling kill: absorbs #10 (SAR table via `--select` property columns).
  - Buildability: hand-code.
  - Long Description: valid; it points to `target drugs`.
- lookup resolve
  - Weekly use: yes. It is the first step of nearly every flow.
  - Wrapper vs leverage: leverage. It detects the input type and routes across 4 endpoints.
  - Transcendence: lookup search is free text only and does not take UniProt accessions or InChIKeys.
  - Sibling kill: none.
  - Buildability: hand-code.
  - Long Description: valid; it points to the absorbed `lookup search`.
- target drugs
  - Weekly use: yes for Marcus and Dana (gene-list triage, case studies).
  - Wrapper vs leverage: leverage. It joins mechanism and molecule.
  - Transcendence: the mechanism list returns IDs only.
  - Sibling kill: none.
  - Buildability: hand-code.
  - Long Description: valid; it points to `target ligands`.
- drug for-indication
  - Weekly use: yes for Dana (Top Workflow 4 in reverse).
  - Wrapper vs leverage: leverage. It joins indication, molecule and mechanism and collapses many EFO rows per drug.
  - Transcendence: Augmented-Nature search_by_indication returns raw indication rows.
  - Sibling kill: absorbs #16 (ATC peers is a lower-demand variant of class browsing).
  - Buildability: hand-code.
  - Long Description: valid; it points to `target drugs`.

### Survivors

| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description | Persona |
|---|---------|---------|-------|--------------|--------------|----------|------------------|---------|
| 1 | Compound dossier | `molecule profile <id\|name>` | 10/10 (3+3+2+2) | hand-code | `// pp:data-source live`. Uses molecule/<id>, mechanism?molecule_chembl_id, drug_indication?molecule_chembl_id, drug_warning?molecule_chembl_id and activity?molecule_chembl_id&pchembl_value__isnull=false&order_by=-pchembl_value&limit=200, aggregated to the top-5 targets and resolved via target/set/, with no external dependencies | Brief Product Thesis ("compound dossiers in one call"), Build Priority 2 and Top Workflows 1 and 4; Augmented-Nature and cyanheads split this across 4+ separate tools | Use this command for a full one-page summary of a single compound. Do NOT use it for a complete ranked target list; use 'molecule targets' instead. | Priya, Dana, Atlas |
| 2 | Per-target activity rollup | `molecule targets <id> [--min-pchembl] [--type]` | 10/10 (3+3+2+2) | hand-code | `// pp:data-source live`. Pages activity?molecule_chembl_id with only= target/pchembl/standard_type fields, groups by target_chembl_id into best/median pChEMBL, n, types and top-2 selectivity gap, then joins pref_name and organism via target/set/ | Brief Top Workflow 2 ("ranked by pChEMBL, grouped by target"); cyanheads bioactivity ranking returns raw rows only | Use this command to list every target a given compound is active on. Do NOT use it to find compounds for a target; use 'target ligands' instead. | Priya, Atlas |
| 3 | Potent ligands for a target | `target ligands <target-id\|gene> [--min-pchembl] [--type] [--limit]` | 10/10 (3+3+2+2) | hand-code | `// pp:data-source live`. Pages activity?target_chembl_id&pchembl_value__gte=N, keeps the best pChEMBL per molecule_chembl_id, and joins pref_name, max_phase, mw_freebase, alogp and qed via molecule/set/ (batches of 50) | Brief Top Workflow 3 and Build Priority 2 ("target dossier... top potent ligands"); Augmented-Nature search_activities lacks per-molecule dedup | Use this command to find the most potent measured compounds for a target. Do NOT use it for approved drugs by mechanism; use 'target drugs' instead. | Marcus, Atlas |
| 4 | Universal ID resolver | `lookup resolve <term>` | 8/10 (3+2+2+1) | hand-code | `// pp:data-source live`. Regex-detects the input type, then routes it: CHEMBL\d+ goes to chembl_id_lookup/<id>; an InChIKey goes to molecule?molecule_structures__standard_inchi_key; a UniProt accession goes to target?target_components__accession; anything else goes to molecule/search?q and target/search?q, ranked with exact pref_name/synonym matches first | Brief Build Priority 3 ("Name/gene to ID resolver"); Top Workflow 1 starts with name to ID | Use this command to turn a name, gene, accession or InChIKey into a ChEMBL ID. Do NOT use it for free-text browsing across many hits; use 'lookup search' instead. | Dana, Atlas, Marcus |
| 5 | Drugs acting on a target | `target drugs <target-id\|gene>` | 8/10 (3+2+2+1) | hand-code | `// pp:data-source live`. Calls mechanism?target_chembl_id (resolving gene symbols via target/search first), then joins pref_name, max_phase and first_approval via molecule/set/, and sorts by phase then approval year | Brief Top Workflow 4 (mechanism + target) and Users ("what drugs hit this target") | Use this command for drugs with a curated mechanism on a target. Do NOT use it for measured potency of research compounds; use 'target ligands' instead. | Marcus, Dana |
| 6 | Drugs for an indication | `drug for-indication "<disease>" [--min-phase]` | 7/10 (2+2+2+1) | hand-code | `// pp:data-source live`. Calls drug_indication?efo_term__icontains (or mesh_heading__icontains), collapses rows to one per molecule at max_phase_for_ind, and joins names via molecule/set/ and action_type/target via mechanism?molecule_chembl_id__in | Brief Top Workflow 4 (indications EFO/MeSH, phase); Augmented-Nature search_by_indication returns unjoined rows | Use this command to list drugs for a disease. Do NOT use it to find drugs for a protein target; use 'target drugs' instead. | Dana, Marcus |

### Killed candidates

| Feature | Kill reason | Closest surviving sibling |
|---------|-------------|---------------------------|
| Selectivity window (`molecule selectivity`) | Same activity rollup as the per-target list; folded in as a top-2 gap field rather than a separate command | `molecule targets` |
| Analogs with property deltas (`molecule analogs`) | Mostly a thin wrapper over the absorbed similarity endpoint; the similarity call is slow (several seconds), the deltas add little leverage, and no research demand was found | `molecule profile` |
| Side-by-side compare (`molecule compare`) | Covered by the absorbed `molecule set` plus `molecule druglike` with `--csv`; little new leverage | `molecule profile` |
| SAR table (`target sar`) | Duplicate of target ligands with property columns; expressible via `--select` | `target ligands` |
| Local activity matrix (`activity matrix`) | Needs a large local activity sync that can't cover 24M rows; partly covered by `analytics --group-by`; speculative demand | `target ligands` |
| Release watch (`release check`) | Low frequency (ChEMBL releases roughly once a year); thin over the absorbed `status get` | none |
| Paper compounds (`document compounds`) | Niche curator workflow with no research evidence; reachable via `activity list --param document_chembl_id=` | `target ligands` |
| Protein family browse (`target family`) | Fans out to per-target count calls; niche; the absorbed `protein-class search` covers discovery | `target drugs` |
| Safety card (`drug safety`) | Strict subset of the compound dossier | `molecule profile` |
| ATC peers (`drug atc-peers`) | Low demand signal; class browsing is served by indication lookup and the absorbed `atc-class list` | `drug for-indication` |