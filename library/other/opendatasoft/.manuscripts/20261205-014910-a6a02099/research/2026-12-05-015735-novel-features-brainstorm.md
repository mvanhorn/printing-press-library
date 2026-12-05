# Novel features brainstorm (subagent audit trail)

## Customer model

- Camille, data journalist at a regional daily. Uses the portal web UI for opendata.paris.fr and data.opendatasoft.com, builds ODSQL URLs by hand. Monday ritual: check which datasets changed on 2-3 portals, export filtered rows. Frustration: no "what changed since last week" view; ODSQL "Unknown field" errors with no suggestion.
- Bastien, civic-tech developer. Curl scripts against several city portals (Paris, Rennes, Toulouse) for equivalent datasets with different ids and column names; geo queries while prototyping. Frustration: federated discovery is N tabs and N curl loops; hand-written within_distance syntax after finding the geo field.
- Priya, policy analyst. Profiles candidate datasets (row count, types, top values, null rates, date range) before exporting parquet. Frustration: a dozen hand-written aggregate queries per dataset; cannot search for datasets that have a given column.
- An AI agent answering public-data questions. Calls thin MCP mirrors without schema awareness, guesses field names, retries on ODSQLError. Frustration: no preflight validation, no find-by-column, no did-you-mean.

## Candidates (pre-cut)

| # | Name | Command | Persona | Source | Verdict |
|---|------|---------|---------|--------|---------|
| C1 | Dataset profile | profile <dataset_id> | Priya, agent | (a)+(b) | keep |
| C2 | ODSQL preflight check | check <dataset_id> --where ... | agent, Camille | (b) | keep |
| C3 | Cross-dataset column finder | has-field <pattern> [--type] | Priya, Bastien, agent | (c) | keep |
| C4 | Changed-since feed | changed --since 7d | Camille | (a)+(b) | keep |
| C5 | Multi-portal federated search | across --portals a,b "<kw>" | Bastien, Camille | (b) | keep |
| C6 | Geo radius query | near <dataset_id> --lat --lon --radius | Bastien | (b) | keep |
| C7 | Group-by stats shortcut | stats | Priya | (b) | kill |
| C8 | Export to file | pull | Camille, Priya | (b) | kill |
| C9 | Flat schema table | fields | agent | (b) | kill |
| C10 | Join-key finder | joinable | Priya | (c) | kill |
| C11 | Staleness audit | stale | Camille | (c) | kill |
| C12 | Schema drift | drift | Bastien | (c) | kill |
| C13 | Citation block | cite | Camille | (a) | kill |
| C14 | Portal overview | portal-summary | Camille | (b) | kill |

## Survivors and kills

### Survivors

| # | Feature | Command | Score | Buildability | Persona |
|---|---------|---------|-------|--------------|---------|
| 1 | ODSQL preflight with did-you-mean | check | 9/10 | hand-code | agent, Camille |
| 2 | Cross-dataset column finder | has-field | 9/10 | hand-code | Priya, Bastien, agent |
| 3 | Dataset profile | profile | 8/10 | hand-code | Priya, agent |
| 4 | Multi-portal federated search | across | 8/10 | hand-code | Bastien, Camille |
| 5 | Changed-since feed | changed | 7/10 | hand-code | Camille |
| 6 | Geo radius query | near | 6/10 | hand-code | Bastien |

### Killed candidates

| Feature | Kill reason | Closest surviving sibling |
|---------|-------------|---------------------------|
| stats | records list --select/--group-by already does this; thin wrapper | profile |
| pull | exports records + redirection already exports past 10k cap | check |
| fields | datasets get covers it; profile shows schema with more context | profile |
| joinable | niche, not weekly; has-field covers shared columns | has-field |
| stale | update_frequency is free text; not verifiable | changed |
| drift | needs snapshot history the store does not keep | profile |
| cite | speculative demand, scores <= 5 | profile |
| portal-summary | wrapper over catalog facets + analytics | across |
