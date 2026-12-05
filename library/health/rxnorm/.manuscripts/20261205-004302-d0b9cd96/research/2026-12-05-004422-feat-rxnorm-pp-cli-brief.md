# RxNorm CLI Brief

## API Identity
- Domain: US clinical drug terminology (NLM RxNorm) plus drug-class relations (RxClass), served by RxNav REST at https://rxnav.nlm.nih.gov/REST
- Users: health-IT engineers, pharmacy/claims data analysts, clinical informaticists, and agents that must turn free-text drug names into stable identifiers
- Data profile: read-only reference data; concepts keyed by RXCUI, term types (IN, BN, SCD, SBD, GPCK, BPCK...), NDC codes, properties, drug classes (ATC, EPC, MoA, VA, MeSH...). Monthly release cadence (version endpoint reports e.g. 02-Nov-2026 / apiVersion 3.1.358).
- Homepage: https://lhncbc.nlm.nih.gov/RxNav/ (docs index https://lhncbc.nlm.nih.gov/RxNav/APIs/ fetched 200)
- Data sources: none (single service; RxNorm and RxClass are both RxNav REST under one host)

## Reachability Risk
- None. Probed 18 endpoints keyless with curl (rxcui, drugs, properties, allProperties, ndcs, approximateTerm, spellingsuggestions, related, ndcstatus, ndcproperties, rxclass byRxcui/classMembers, historystatus, version, generic, brands, relatedndc): all 200 JSON. Terms of service: max 20 requests/second per IP; no key.
- Probe-safe endpoint used: GET /version.json

## Top Workflows
1. Normalize a messy drug name to an RXCUI (exact via /rxcui?name, then approximateTerm fuzzy fallback, then spelling suggestions)
2. Explore a concept: properties, related ingredients/brands/clinical drugs (/related?tty=, /allrelated), generic equivalent of a brand product
3. NDC lookups: NDC -> status/RXCUI/labeler/packaging (/ndcstatus, /ndcproperties); RXCUI -> NDC list (/ndcs, /allhistoricalndcs)
4. Drug classes: which ATC/EPC/MoA/VA classes a drug belongs to (/rxclass/class/byRxcui, byDrugName), class members (/rxclass/classMembers), class search (/rxclass/class/byName)
5. History: was this RXCUI retired/remapped and what is the active replacement (/historystatus, /active)

## Table Stakes
- Every documented RxNorm GET resource and the main RxClass resources as typed commands
- JSON output by default for agents, table output for humans
- Exact, approximate, and spelling lookups
- NDC normalization (accept 10-digit hyphenated and 11-digit forms)

## Data Layer
- Primary entities: concept (rxcui, name, tty), ndc (ndc11 -> rxcui, status), class (classId, className, classType)
- Sync cursor: none (reference data; cache by lookup). A local SQLite cache of resolved names, concepts, NDCs makes repeated batch normalization cheap and respects the 20 req/s limit.
- FTS/search: local search over cached concept names

## Product Thesis
- Name: rxnorm-pp-cli
- Why it should exist: Existing wrappers (python RxNorm clients, R rxnorm package, a few MCP servers) are thin endpoint mirrors. An agent needs one command that takes any drug string (brand, misspelling, NDC) and returns the canonical ingredient RXCUI, its generic, NDCs and classes, with batch input and caching under the rate limit.

## Build Priorities
1. Full endpoint mirror of RxNorm REST + RxClass REST (read-only GETs)
2. `resolve` novel command: string/NDC -> best RXCUI with exact/approximate/spelling cascade and confidence
3. `card` novel command: one-shot drug profile (properties, ingredients, brands, generic, NDC count, ATC/EPC classes)
4. Batch normalize from file/stdin with client-side 20 req/s rate limiting
5. Local cache store and search
