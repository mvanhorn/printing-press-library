# EBI OLS CLI Absorb Manifest

Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2: accepted the recommended shipping scope. Read-only only; no stubs; no paid/credentialed features. LLM-embedding endpoints dropped (not generic browsing; experimental). GO gene-product annotations out of scope (QuickGO lane).

Sources: ols-client (cthoyt), ols-py (marius-mather), seandavi/ols-mcp-server, contextualizer-ai ols-mcp, OLS4 web UI.

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | List ontologies | ols-client list_ontologies, seandavi/ols-mcp-server | (generated endpoint) ontologies list | paged, --json/--select, synced to SQLite |
| 2 | Get ontology metadata | ols-client get_ontology, ols-mcp get_ontology_info | (generated endpoint) ontologies get | version/loaded/term counts in one view |
| 3 | Full-text term search | ols-mcp search_terms, ols-client search | (generated endpoint) search query | ontology/type/exact/obsolete filters, agent JSON |
| 4 | Autocomplete suggest | OLS UI, ols-py suggest | (generated endpoint) search suggest | scripting-friendly |
| 5 | Select (fast typeahead w/ docs) | ols-py select | (generated endpoint) search select | ontology filter |
| 6 | Get term by IRI in ontology | ols-client get_term, ols-mcp get_term_info | (generated endpoint) terms get | IRI double-encoding handled automatically |
| 7 | Find term by CURIE/obo_id across ontologies | ols-py terms(obo_id) | (generated endpoint) terms find | lists every ontology that contains it |
| 8 | Defining-ontology lookup | ols-py findByIdAndIsDefiningOntology | (generated endpoint) terms defining | one call, no IRI needed |
| 9 | Term parents | ols-client get_parents, ols-mcp get_term_parents | (generated endpoint) terms parents | IRI encoding handled |
| 10 | Term children | ols-client get_children, ols-mcp get_term_children | (generated endpoint) terms children | paged |
| 11 | Term ancestors | ols-client iter_ancestors, ols-mcp get_term_ancestors | (generated endpoint) terms ancestors | paged |
| 12 | Term descendants | ols-client iter_descendants | (generated endpoint) terms descendants | paged |
| 13 | Hierarchical (part_of) parents/children/ancestors | ols-py hierarchical* | (generated endpoint) terms hierarchical-parents / hierarchical-children / hierarchical-ancestors | includes part_of/develops_from edges |
| 14 | Ontology roots | ols-client get_roots | (generated endpoint) terms roots | preferred-roots variant too |
| 15 | List terms in ontology | ols-client iter_terms | (generated endpoint) terms list | paged |
| 16 | Ontology properties | ols-py properties | (generated endpoint) properties list | |
| 17 | Property by IRI | ols-py property | (generated endpoint) properties get | IRI encoding handled |
| 18 | Individuals in ontology | ols-py individuals | (generated endpoint) individuals list | |
| 19 | Individual by IRI | ols-py individual | (generated endpoint) individuals get | IRI encoding handled |
| 20 | OLS stats | OLS UI home | (generated endpoint) stats get | |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Batch term resolver | resolve | hand-code | Picks the right OLS lookup endpoint per input and follows term_replaced_by chains in one pass. | Use this command to canonicalize IDs or labels and detect obsolete terms. Do NOT use it to translate a term into another ontology; use 'map' instead. Do NOT use it to list every cross-reference; use 'xrefs' instead. |
| 2 | Lineage path view | lineage | hand-code | Builds root-to-term paths from the OLS graph edges, which no single endpoint returns. | Use this command to show how a single term connects up to its roots. Do NOT use it to test membership under a category; use 'is-a' instead. Do NOT use it to find what two terms share; use 'common-ancestor' instead. |
| 3 | Unified xrefs view | xrefs | hand-code | Merges obo_xref and database_cross_reference, which use different shapes and prefix casing. | Use this command to list all cross-references of one term. Do NOT use it to get the single best equivalent term in a target ontology; use 'map' instead. |
| 4 | Cross-ontology map | map | hand-code | Tries xrefs first, then exact label and synonym search in the target ontology, and tags the method. | Use this command to translate terms into a named target ontology. Do NOT use it to canonicalize IDs within their own ontology; use 'resolve' instead. Do NOT use it to list all xrefs; use 'xrefs' instead. |
| 5 | Subsumption check | is-a | hand-code | Batches ancestor membership tests that would otherwise need paging and set logic per term. | Use this command to test whether terms fall under a category. Do NOT use it to display a term's full path to root; use 'lineage' instead. |
| 6 | Common ancestor | common-ancestor | hand-code | Intersects ancestor sets across terms and ranks them by graph depth. | Use this command to find what several terms share. Do NOT use it to test a term against a known category; use 'is-a' instead. |

Scores: resolve=9/10, lineage=9/10, xrefs=8/10, map=8/10, is-a=7/10, common-ancestor=6/10. Hand-code count: 6; spec-emits: 0. Stubs: none.
