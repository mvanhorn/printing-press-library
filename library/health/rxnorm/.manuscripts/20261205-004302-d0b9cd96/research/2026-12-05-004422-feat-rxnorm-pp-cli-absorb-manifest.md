# rxnorm-pp-cli Absorb Manifest

Accepted under lane policy rev 2: agent decision under overnight batch authorization (2026-12-05). Read-only commands only; nothing needs credentials or paid plans, so nothing dropped. No stubs.

Sources: pynorm-sdk (PyPI), rxnav-api (npm), rxnormie (npm), sidneybissoli/medical-terminologies-mcp, JamesANZ/medical-mcp, @pipeworx/mcp-rxnorm.

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Name -> RXCUI exact lookup | rxnav-api npm, pynorm-sdk findRxcuiByString | (generated endpoint) rxcui find-by-string | --search 2 normalized, --json, --select |
| 2 | ID -> RXCUI (idtype NDC, UMLS, etc.) | pynorm-sdk findRxcuiById | (generated endpoint) rxcui find-by-id | typed idtype values |
| 3 | Approximate term match | medical-terminologies-mcp search | (generated endpoint) approximate-term get | maxEntries, option flags |
| 4 | Spelling suggestions | pynorm-sdk | (generated endpoint) spelling-suggestions get | |
| 5 | Drugs by name (concept groups) | rxnormie getDrugs | (generated endpoint) drugs get | |
| 6 | Display names autocomplete | pynorm-sdk getDisplayTerms | (generated endpoint) display-names list | |
| 7 | Concept properties | medical-terminologies-mcp concept details | (generated endpoint) rxcui properties | |
| 8 | All properties by category | pynorm-sdk getAllProperties | (generated endpoint) rxcui all-properties | |
| 9 | Single property | pynorm-sdk getRxProperty | (generated endpoint) rxcui property | |
| 10 | Related by TTY / relationship | medical-terminologies-mcp ingredients | (generated endpoint) rxcui related | |
| 11 | All related info | pynorm-sdk getAllRelatedInfo | (generated endpoint) rxcui all-related | |
| 12 | Generic product of brand | pynorm-sdk getGenericProduct | (generated endpoint) rxcui generic | |
| 13 | Active products for obsolete concept | pynorm-sdk findActiveProducts | (generated endpoint) rxcui active | |
| 14 | History status | pynorm-sdk getRxcuiHistoryStatus | (generated endpoint) rxcui history-status | |
| 15 | Filter by property | pynorm-sdk filterByProperty | (generated endpoint) rxcui filter | |
| 16 | NDCs for concept | medical-terminologies-mcp rxcui->ndc | (generated endpoint) rxcui ndcs | |
| 17 | All historical NDCs | pynorm-sdk getAllHistoricalNDCs | (generated endpoint) rxcui historical-ndcs | |
| 18 | NDC status | pynorm-sdk getNDCStatus | (generated endpoint) ndc status | |
| 19 | NDC properties | pynorm-sdk getNDCProperties | (generated endpoint) ndc properties | |
| 20 | Related NDCs | pynorm-sdk findRelatedNDCs | (generated endpoint) ndc related | |
| 21 | NDCs by status | pynorm-sdk getAllNDCsByStatus | (generated endpoint) ndc by-status | |
| 22 | Multi-ingredient brands | pynorm-sdk getMultiIngredBrand | (generated endpoint) brands get | |
| 23 | Concepts by TTY / status | pynorm-sdk getAllConceptsByTTY/Status | (generated endpoint) concepts by-tty / by-status | |
| 24 | Reformulation concepts | pynorm-sdk | (generated endpoint) concepts reformulation | |
| 25 | Proprietary info | pynorm-sdk | (generated endpoint) rxcui proprietary | |
| 26 | Metadata lists (idtypes, termtypes, relatypes, sourcetypes, propnames, propcategories, relapaths, version) | pynorm-sdk | (generated endpoint) meta * | |
| 27 | Classes for drug RXCUI / drug name | medical-terminologies-mcp classes, rxnav-api rxclass | (generated endpoint) rxclass by-rxcui / by-drug-name | relaSource filter |
| 28 | Class search by name / id | rxnav-api rxclass | (generated endpoint) rxclass by-name / by-id | |
| 29 | Class members | rxnav-api rxclass | (generated endpoint) rxclass members | |
| 30 | Class tree / context / graph | rxnav-api rxclass | (generated endpoint) rxclass tree / context / graph | |
| 31 | All classes, class types, rela sources, relas | rxnav-api rxclass | (generated endpoint) rxclass all / types / rela-sources / relas | |
| 32 | Similar classes | rxnav-api rxclass | (generated endpoint) rxclass similar | |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Resolve cascade (10/10) | resolve | hand-code | exact -> approximate -> spelling cascade with NDC routing, confidence, batch input, 20 req/s limiter | Use this command to turn messy drug strings or NDCs into one best RXCUI with match method and confidence. Do NOT use it for a full drug profile; use 'card' instead. |
| 2 | Drug card (9/10) | card | hand-code | joins properties, related IN/BN/SCD, generic, NDC count, ATC/EPC classes in one record | Use this command for a full profile of one drug. Do NOT use it to match lists of names; use 'resolve' instead. |
| 3 | NDC audit (9/10) | ndc audit | hand-code | normalizes 4-4-2/5-3-2/5-4-1/11-digit NDCs and batch-checks status, RXCUI, labeler | Use this command to check status and RXCUI mapping for lists of NDCs. Do NOT use it for RXCUI lists; use 'remap' instead. |
| 4 | RXCUI remap (8/10) | remap | hand-code | batch historystatus with active-product fallback | Use this command to find retired RXCUIs in a list and their active replacements. Do NOT use it for NDCs; use 'ndc audit' instead. |
| 5 | Class overlap (7/10) | class-overlap | hand-code | fan-out class lookup per drug plus local set intersection | none |
| 6 | Value set (6/10) | valueset | hand-code | class members expanded to SCD/SBD products (and NDCs) as flat CSV/JSON | none |
| 7 | Code crosswalk (6/10) | crosswalk | hand-code | pivots allProperties source codes into one row per RXCUI | none |
