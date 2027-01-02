## Customer model

Neither `## User Vision` nor `## Codebase Intelligence` is in the brief, so Pass 2 sources (e) and (f) are not used.

1. Dana, credentialing coordinator at a 40-clinic medical group
   - Today: Exports the provider roster from the credentialing system. Pastes NPIs one at a time into the npiregistry.cms.hhs.gov web form. Checks by eye that each is active and that the name and specialty match. Copies license numbers by hand into a spreadsheet.
   - Weekly ritual: Re-verifies new hires and the providers due for re-credentialing (20-150 NPIs). Before each payer enrollment packet, confirms the state license and primary taxonomy on file.
   - Frustration: The web UI has no batch mode. A typo in one digit only turns up after a failed lookup. A deactivated NPI looks the same as a mistyped one until she digs in. She cannot tell what changed in a record since she last checked it.

2. Raj, revenue-cycle analyst at a billing company
   - Today: Claims come back denied for an NPI/name mismatch or an inactive rendering or referring provider. He searches the registry by name and state, scans up to 200 rows by eye, and guesses which "John Smith MD" is the right one.
   - Weekly ritual: Works the denial queue. Resolves referring-provider names from faxes and claims into NPIs. Confirms the billing org's NPI-2 and its authorized official before enrollment forms go out.
   - Frustration: Name searches return many near-duplicates with no ranking. Org lookups need wildcards and a second step to see who the authorized official is. The API returns 200 even when the request was bad.

3. Mei, provider-data engineer at a payer or health-tech startup
   - Today: She has a Python script around the API that ignores the Errors envelope. Monthly she refreshes a few thousand cached provider rows and diffs them in SQL. She is aware of the hourly query cap and the dissemination-file rule.
   - Weekly ritual: Refreshes the providers her product touched this week. Flags address, taxonomy, and status changes for the directory team. Feeds clean rows to pipelines and agents.
   - Frustration: There is no change feed. She has to snapshot and diff records herself, and too many lookups trip the rate limit.

4. An agent resolving "who is this provider" for a referral or intake workflow
   - Today: It calls a thin MCP wrapper that returns raw nested JSON. It cannot pick the best candidate from a name, credential, and zip, and it treats a 200 Errors response as success.
   - Weekly ritual: Many single resolutions per day, each needing one confident NPI or an honest "ambiguous".
   - Frustration: It has no match confidence and no typed failures.

## Candidates (pre-cut)

| # | Name | Command | Description | Persona | Source | Long Description | Inline kill/keep |
|---|------|---------|-------------|---------|--------|------------------|------------------|
| C1 | Roster check | `roster check <file>` | Reads a CSV or a list of NPIs with optional expected name and taxonomy. Runs the offline Luhn check first, then does paced live lookups (cache-first with `--max-age`). Classifies each row as invalid-checkdigit, not-found, deactivated, active-match, or active-mismatch (name/taxonomy). | Dana, Raj | (a) persona; brief Build Priority 3, Top Workflow 3 | Use this command to verify a list of NPIs against expected names or taxonomies. Do NOT use this command to detect what changed in already-cached records; use 'providers diff' instead. Do NOT use it for offline check-digit-only validation; use 'validate' instead. | Keep. No LLM. Live calls are paced and capped (`--max`, default 200), and cache hits skip the network. |
| C2 | Best-match resolver | `providers match --name "John Smith" --state WA [--zip 98101 --credential MD --taxonomy "Cardio*"]` | Runs the registry search (one to two pages), then ranks candidates with a deterministic score: exact last/first name, alias, credential, zip5 on the LOCATION address, taxonomy match, active status. Returns the top N with score and reasons, and exits nonzero (code 3) when the top two tie. | Raj, agent | (a) persona; Top Workflows 1-2 | Use this command to turn a name plus partial context into one ranked NPI. Do NOT use this command to list every provider matching filters; use 'providers search' instead. | Keep. The scoring is mechanical, not an LLM. |
| C3 | Authorized-official reverse lookup | `officials find --first Jane --last Doe [--state TX]` | Searches with `name_purpose=AO` and `enumeration_type=NPI-2`. Lists every organization where this person is the authorized official, with org NPI, title, phone, and status. | Raj, Dana | (b) authorized officials; Top Workflow 4 | Use this command to find organizations by the person who is their authorized official. Do NOT use this command to find organizations by organization name; use 'providers search --organization-name' instead. | Keep. The API supports AO as a native filter, but no absorbed tool exposes it as a person-centric view. |
| C4 | Record drift | `providers diff [--npi ...] [--older-than 30d]` | Re-fetches cached NPIs whose snapshot is older than a threshold, with pacing and `--max`. Compares field by field against the stored snapshot (status, names, LOCATION address, phone, taxonomies, licenses, `last_updated`) and emits only changed fields. | Mei, Dana | (c) local store; brief Data Layer "changes can be detected on refresh" | Use this command to see what changed in providers you have already looked up. Do NOT use this command to verify a fresh roster file; use 'roster check' instead. | Keep. Calls are bounded by the cache size and `--max`. |
| C5 | License audit | `providers licenses <npi...> \| --cached` | One row per taxonomy (code, desc, state, license, primary). Flags a missing license number, a license state that differs from the LOCATION address state, no primary taxonomy, or more than one primary. | Dana | (b) state licenses, taxonomies | Use this command to audit taxonomy license and state consistency. Do NOT use this command for general tabular export of a record; use 'providers flatten' instead. | Keep. Mechanical rules. |
| C6 | Taxonomy helper | `taxonomy list [--like cardio]` | Lists the taxonomy codes and descriptions seen in cached records, with counts. | Raj | (b) taxonomy codes; Build Priority 5 | none | Weak: it only knows taxonomies already seen locally. The full NUCC table would be a curated static reference outside the API. |
| C7 | Specialty-near finder | `providers near --taxonomy "Cardiology" --city Seattle --state WA` | Auto-paged taxonomy plus location search. | Raj | (a) | none | Kill: identical to `providers search` with filters. |
| C8 | Co-located providers | `providers colocated <npi>` | Gets the NPI's LOCATION address, pages a postal_code search, and keeps providers whose normalized address line 1 matches. | Raj (referrals) | (b) practice locations | none | Questionable: address normalization is fuzzy, results are capped at 2100, and the call volume is up to about 11 per run. |
| C9 | Check-digit typo suggestions | `validate --suggest` | For an invalid NPI, generates single-digit substitutions and adjacent transpositions that pass Luhn. | Dana | (b) | none | It is a flag on absorbed `validate`, not a new command. |
| C10 | Stale-record finder | `providers stale --years 3` | Lists cached providers whose registry `last_updated` is older than N years (likely outdated addresses). | Mei | (c) local | none | Keep-check. It overlaps C4 and C1 output columns. |
| C11 | Deactivated scan | `providers deactivated` | Lists cached NPIs whose status is not active. | Dana, Mei | (c) local | none | Overlaps C1 and C4. |
| C12 | Duplicate NPI compare | `providers compare <npi> <npi>` | Field-level diff of two records, for orgs with multiple subpart NPIs. | Mei | (b) NPI-2 subparts | none | Niche. Not in the brief's workflows. |
| C13 | Cache browse | `cache list --state WA --taxonomy ...` | Filters the local store. | Mei | (c) | none | Kill: the framework `search`, `--select`, and `--csv` already cover it. |
| C14 | Taxonomy headcount | `taxonomy count "Cardiology" --state WA` | Counts providers per taxonomy and location. | Mei | (a) | none | Kill: the ~2100 result cap makes counts above the cap wrong, and paging to the cap is heavy on the hourly limit. |

## Survivors and kills

Pass 3 answers per survivor:

- C1 `roster check`
  - Weekly use: yes. Dana's re-credentialing batches and Raj's denial queue.
  - Wrapper vs leverage: leverage. It chains an offline Luhn gate, cache-first paced lookups, expected-value matching, and a status taxonomy into one report.
  - Transcendence: ropensci only offers `npi_is_valid`. No MCP batches with pacing or mismatch detection.
  - Sibling kill: absorbs C11 (deactivated scan) as a status column and C10 (staleness) as a `last_updated` age column.
  - Buildability: hand-code.
  - Long Description: valid. It references `providers diff` and `validate`, which both survive or are absorbed.
- C2 `providers match`
  - Weekly use: yes. Raj daily, and the agent on every resolution.
  - Wrapper vs leverage: leverage. Deterministic ranking with reasons, plus a tie exit code.
  - Transcendence: no existing tool ranks candidates.
  - Sibling kill: replaces C7.
  - Buildability: hand-code.
  - Long Description: valid. It references `providers search`.
- C3 `officials find`
  - Weekly use: moderate. Enrollment packets, and fraud or ownership checks.
  - Wrapper vs leverage: thin in API terms, but it is a person-centric view no absorbed tool provides, and it adds a dedupe by org NPI and an AO title/phone table.
  - Sibling kill: none.
  - Buildability: hand-code. The spec has one endpoint, so the generator emits only `providers search`.
  - Long Description: valid.
- C4 `providers diff`
  - Weekly use: yes for Mei, monthly for Dana.
  - Wrapper vs leverage: leverage. Snapshot-versus-live field diff stands in for the change feed the API lacks.
  - Sibling kill: absorbs C10 (stale) as `--older-than` and C11 as status-change rows.
  - Buildability: hand-code. It calls hintIfUnsynced when the store is empty.
  - Long Description: valid. It references `roster check`.
- C5 `providers licenses`
  - Weekly use: yes for Dana before payer enrollment.
  - Wrapper vs leverage: leverage. Cross-field consistency rules (license state vs location state, primary count).
  - Sibling kill: none. Flatten exports rows but does not judge them.
  - Buildability: hand-code. With `--cached` it calls hintIfUnsynced and hintIfStale.
  - Long Description: valid. It references absorbed `providers flatten`.

### Survivors

| # | Feature | Command | Score | Buildability | How It Works | Evidence | Persona | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|---------|------------------|
| 1 | Roster check | `roster check <file>` | 10/10 (DF3 UP3 BF2 RB2) | hand-code | Runs an offline Luhn check per row. It then serves the lookup from the local provider cache, or from `GET /api/?version=2.1&number=` paced at about 1 req/s with `--max` (default 200), and classifies each row as invalid/not-found/deactivated/match/mismatch against the expected name and taxonomy columns. `// pp:data-source auto` | Brief Top Workflow 3 and Build Priority 3; the brief's Product Thesis (no tool checks a roster with pacing); ropensci `npi_is_valid` is offline-only | Dana, Raj | Use this command to verify a list of NPIs against expected names or taxonomies. Do NOT use this command to detect what changed in already-cached records; use 'providers diff' instead. Do NOT use it for offline check-digit-only validation; use 'validate' instead. |
| 2 | Best-match resolver | `providers match --name ... --state ... [--zip --credential --taxonomy]` | 8/10 (DF3 UP2 BF2 RB1) | hand-code | Runs one to two pages of the registry search with name, state, and taxonomy filters, then ranks results locally by a fixed weighted score (name exact or alias, credential, LOCATION zip5, taxonomy, active status). It emits score and reasons and exits 3 on a top-two tie. `// pp:data-source live` | Brief Top Workflows 1-2 ("resolve who is this provider from a name, specialty, or location"); the MCP wrappers return unranked raw JSON | Raj, agent | Use this command to turn a name plus partial context into one ranked NPI. Do NOT use this command to list every provider matching filters; use 'providers search' instead. |
| 3 | Authorized-official reverse lookup | `officials find --first ... --last ... [--state]` | 7/10 (DF2 UP2 BF2 RB1) | hand-code | Calls `GET /api/` with `name_purpose=AO`, `enumeration_type=NPI-2`, and first/last name (plus state), auto-paged to `--max`, then tabulates org NPI, org name, AO title, AO phone, and status, deduped by NPI. `// pp:data-source live` | Brief Top Workflow 4 (orgs plus authorized official); the brief documents the `name_purpose` AO param; no absorbed tool exposes it | Raj, Dana | Use this command to find organizations by the person who is their authorized official. Do NOT use this command to find organizations by organization name; use 'providers search --organization-name' instead. |
| 4 | Record drift | `providers diff [--npi ...] [--older-than 30d] [--max N]` | 8/10 (DF3 UP2 BF2 RB1) | hand-code | Selects cached provider snapshots older than the threshold, re-fetches each via `GET /api/?number=` with pacing and a cap, compares status, names, LOCATION address and phone, taxonomies, licenses, and `last_updated_epoch`, writes the new snapshot, and emits only the changed fields. Calls hintIfUnsynced on an empty store. `// pp:data-source auto` | Brief Data Layer ("changes can be detected on refresh"; no change feed); Mei's need for a manual snapshot diff | Mei, Dana | Use this command to see what changed in providers you have already looked up. Do NOT use this command to verify a fresh roster file; use 'roster check' instead. |
| 5 | License audit | `providers licenses <npi...> \| --cached` | 8/10 (DF3 UP2 BF2 RB1) | hand-code | Reads each record's `taxonomies` (from the cache, or live via `GET /api/?number=`) and `addresses`, emits one row per taxonomy, and flags a missing license, license state not equal to LOCATION state, zero primaries, or more than one primary. Calls hintIfUnsynced and hintIfStale with `--cached`. `// pp:data-source auto` | The brief's data profile lists taxonomy license, state, and primary; credentialing users named in the brief | Dana | Use this command to audit taxonomy license and state consistency. Do NOT use this command for general tabular export of a record; use 'providers flatten' instead. |

### Killed candidates

| Feature | Kill reason | Closest surviving sibling |
|---------|-------------|---------------------------|
| C6 Taxonomy helper (`taxonomy list`) | It only knows taxonomies already cached, and a full NUCC code table would be a curated static reference outside the API. Score 4/10 (DF2 UP1 BF1 RB0); taxonomy wildcard search already exists in the API. | `providers match --taxonomy` (and absorbed `providers search --taxonomy-description "Card*"`) |
| C7 Specialty-near finder | A pure wrapper over the search filters. | `providers match` |
| C8 Co-located providers | Fuzzy address normalization, the 2100 cap, and up to about 11 calls per run against the hourly limit. Hard to verify. Score 4/10. | `providers match --zip` |
| C9 Check-digit typo suggestions | It is a flag on absorbed `validate`, not a novel command. | `roster check` (it reports invalid-checkdigit rows) |
| C10 Stale-record finder | Duplicates the `providers diff --older-than` selection and the `last_updated` age column in the roster report. | `providers diff` |
| C11 Deactivated scan | Covered by the roster check status column and diff status-change rows. | `roster check` |
| C12 Duplicate NPI compare | Niche, with no workflow evidence in the brief. Score 4/10. | `providers diff` |
| C13 Cache browse | Reimplements the framework `search` plus `--select`/`--csv`. `cache` is not reserved, but the command adds nothing. | `providers diff` (store-backed) |
| C14 Taxonomy headcount | The ~2100 result cap makes counts wrong, and paging to the cap burns the hourly query limit. | `officials find` / `providers match` (no aggregate survivor) |