---
name: pp-rxnorm
description: "Turn any drug name, misspelling, or NDC into RxNorm identifiers, with profiles, NDC audits, remaps, and drug classes in one keyless CLI. Trigger phrases: `get the rxcui for`, `normalize these drug names`, `what ndcs map to`, `what drug class is`, `is this ndc active`, `use rxnorm`, `run rxnorm`."
author: "Matt Van Horn"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - rxnorm-pp-cli
    install:
      - kind: go
        bins: [rxnorm-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/health/rxnorm/cmd/rxnorm-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/health/rxnorm/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# RxNorm — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `rxnorm-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install rxnorm --cli-only
   ```
2. Verify: `rxnorm-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/health/rxnorm/cmd/rxnorm-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Every RxNav RxNorm and RxClass REST resource as a typed command, plus a resolve cascade that picks the best RXCUI, a one-shot drug card, batch NDC audits, and release remaps. Calls stay under the NLM 20 requests per second limit automatically.

## When to Use This CLI

Use this CLI when a task needs US drug identifiers: normalizing medication names or NDCs to RXCUIs, finding generics, brands, NDCs, or drug classes, or keeping stored RXCUIs current across RxNorm releases.

## Anti-triggers

Do not use this CLI for:
- Do not use it for clinical dosing, interaction, or safety advice; it reports terminology only
- Do not use it for non-US drug products outside RxNorm coverage
- Do not use it for FDA adverse events or recalls; use an openFDA tool

## Unique Capabilities

### Normalization
- **`resolve`** — Turn any drug string, misspelling, or NDC into the best RXCUI with match method and confidence.

  _Reach for this whenever free text must become a canonical RxNorm identifier._

  ```bash
  rxnorm-pp-cli resolve "lipitor 20 mg" --agent
  ```
- **`ndc audit`** — Normalize a list of NDCs in any format and report status, RXCUI, and labeler for each.

  _Use it to clean claim or inventory NDC lists before analysis._

  ```bash
  rxnorm-pp-cli ndc audit 0071-0155-23 00069306030 --agent
  ```
- **`remap`** — Find retired or remapped RXCUIs in a list and their current active replacements.

  _Run it after each monthly RxNorm release to keep stored identifiers current._

  ```bash
  rxnorm-pp-cli remap 1000004 617314 --agent
  ```
- **`crosswalk`** — Map RXCUIs to their source codes such as VUID, MMSL, SNOMED CT, and ATC in one table.

  _Use it when an interface needs RxNorm IDs translated to another vocabulary._

  ```bash
  rxnorm-pp-cli crosswalk 83367 617312 --agent
  ```

### Drug profiles
- **`card`** — One record with a drug's properties, ingredients, brands, generic, NDC count, and drug classes.

  _Use it when an agent needs the whole picture of one drug without chaining calls._

  ```bash
  rxnorm-pp-cli card atorvastatin --agent
  ```
- **`class-overlap`** — Show drug classes shared by two or more drugs in a medication list.

  _Use it as a mechanical therapeutic-duplication flag during med list review._

  ```bash
  rxnorm-pp-cli class-overlap lisinopril benazepril metoprolol --agent
  ```
- **`valueset`** — Expand a drug class into its clinical and branded products, optionally with NDCs.

  _Use it to build class-based value sets for quality measures or formularies._

  ```bash
  rxnorm-pp-cli valueset N02BA --rela-source ATC --agent
  ```

## Command Reference

**approximate-term** — Fuzzy-match a drug string to concepts

- `rxnorm-pp-cli approximate-term` — Get concepts and atoms approximately matching a query with scores (getApproximateMatch)

**brands** — Brands containing specified ingredients

- `rxnorm-pp-cli brands` — Get brands containing all specified ingredient RXCUIs (getMultiIngredBrand)

**concepts** — List concepts by term type, status or reformulation

- `rxnorm-pp-cli concepts by-status` — List concepts with the given status (getAllConceptsByStatus)
- `rxnorm-pp-cli concepts by-tty` — List concepts with the given term types (getAllConceptsByTTY)
- `rxnorm-pp-cli concepts reformulation` — List concepts related by reformulation_of (getReformulationConcepts)

**display-names** — Auto-complete vocabulary

- `rxnorm-pp-cli display-names` — Get all strings used for drug name auto-completion (getDisplayTerms). Large response.

**drugs** — Find drug products related to a name

- `rxnorm-pp-cli drugs` — Get drug products (SCD, SBD, packs) related to an ingredient, brand or drug name (getDrugs)

**meta** — RxNorm metadata: versions, identifier types, term types, relationships, properties

- `rxnorm-pp-cli meta id-types` — Identifier types accepted by rxcui find-by-id (getIdTypes)
- `rxnorm-pp-cli meta prop-categories` — Property categories (getPropCategories)
- `rxnorm-pp-cli meta prop-names` — Property names (getPropNames)
- `rxnorm-pp-cli meta rela-paths` — Relationship paths from one term type to another (getRelaPaths)
- `rxnorm-pp-cli meta rela-types` — RxNorm relationship types (getRelaTypes)
- `rxnorm-pp-cli meta source-types` — Source vocabularies (getSourceTypes)
- `rxnorm-pp-cli meta term-types` — RxNorm term types (getTermTypes)
- `rxnorm-pp-cli meta version` — RxNorm data set and API versions (getRxNormVersion)

**ndc** — Look up National Drug Codes: status, properties and related NDCs

- `rxnorm-pp-cli ndc by-status` — List NDCs with a given status (getAllNDCsByStatus). Large response.
- `rxnorm-pp-cli ndc properties` — Get NDC details: labeler, packaging, marketing category (getNDCProperties)
- `rxnorm-pp-cli ndc related` — Get NDCs related by product, concept or drug (findRelatedNDCs)
- `rxnorm-pp-cli ndc status` — Get the status and RxNorm mapping history of an NDC (getNDCStatus)

**rxclass** — RxClass drug classes: classes for a drug, class members, hierarchy and similarity

- `rxnorm-pp-cli rxclass all` — List all classes, optionally limited by class type (getAllClasses)
- `rxnorm-pp-cli rxclass by-drug-name` — Get classes containing a drug by name (getClassByRxNormDrugName)
- `rxnorm-pp-cli rxclass by-id` — Find classes by class identifier (findClassesById)
- `rxnorm-pp-cli rxclass by-name` — Find classes by class name (findClassByName)
- `rxnorm-pp-cli rxclass by-rxcui` — Get classes containing a drug RXCUI (getClassByRxNormDrugId)
- `rxnorm-pp-cli rxclass context` — Get paths from a class to the root of its hierarchies (getClassContexts)
- `rxnorm-pp-cli rxclass graph` — Get classes along the path from a class to the root (getClassGraphBySource)
- `rxnorm-pp-cli rxclass members` — Get drug members of a class (getClassMembers)
- `rxnorm-pp-cli rxclass rela-sources` — List sources of drug-class relations (getSourcesOfDrugClassRelations)
- `rxnorm-pp-cli rxclass relas` — List relationships expressed by a relation source (getRelas)
- `rxnorm-pp-cli rxclass similar` — Classes with similar clinically-significant ingredients (findSimilarClassesByClass)
- `rxnorm-pp-cli rxclass spelling-suggestions` — Drug or class names similar to a string (getSpellingSuggestions)
- `rxnorm-pp-cli rxclass tree` — Get subclasses or descendants of a class (getClassTree)
- `rxnorm-pp-cli rxclass types` — List class types (getClassTypes)

**rxcui** — Look up RxNorm concepts by name or identifier and explore a concept's properties, relations, NDCs and history

- `rxnorm-pp-cli rxcui active` — Find active products approximately corresponding to an archived or obsolete product (findActiveProducts)
- `rxnorm-pp-cli rxcui all-properties` — Get concept details by property category (getAllProperties)
- `rxnorm-pp-cli rxcui all-related` — Get all concepts related directly or indirectly to a concept (getAllRelatedInfo)
- `rxnorm-pp-cli rxcui filter` — Return the RXCUI only if it has the given property value (filterByProperty)
- `rxnorm-pp-cli rxcui find-by-id` — Find RXCUIs associated with an identifier from another vocabulary, e.g. NDC or ATC (findRxcuiById)
- `rxnorm-pp-cli rxcui find-by-string` — Find RXCUIs whose name matches a drug string (findRxcuiByString)
- `rxnorm-pp-cli rxcui generic` — Get the unbranded concept corresponding to a branded product (getGenericProduct)
- `rxnorm-pp-cli rxcui historical-ndcs` — Get every NDC ever associated with a concept (getAllHistoricalNDCs)
- `rxnorm-pp-cli rxcui history-status` — Get status, history, remapping and attributes of a concept (getRxcuiHistoryStatus)
- `rxnorm-pp-cli rxcui name` — Get the name of a concept (getRxNormName)
- `rxnorm-pp-cli rxcui ndcs` — Get National Drug Codes currently associated with a concept (getNDCs)
- `rxnorm-pp-cli rxcui properties` — Get concept name, term type and synonym (getRxConceptProperties)
- `rxnorm-pp-cli rxcui property` — Get one property of a concept (getRxProperty)
- `rxnorm-pp-cli rxcui proprietary` — Get strings from RxNorm source vocabularies for a concept (getProprietaryInformation)
- `rxnorm-pp-cli rxcui related` — Get concepts related by term type (tty) or relationship (rela) (getRelatedByType / getRelatedByRelationship)

**spelling-suggestions** — Spelling suggestions for drug names

- `rxnorm-pp-cli spelling-suggestions` — Get drug name strings similar to a misspelled name (getSpellingSuggestions)


**card**


- `rxnorm-pp-cli card` — One record with a drug's properties, ingredients, brands, generic, NDC count, and drug classes.


**class-overlap**


- `rxnorm-pp-cli class-overlap` — Show drug classes shared by two or more drugs in a medication list.


**crosswalk**


- `rxnorm-pp-cli crosswalk` — Map RXCUIs to their source codes such as VUID, MMSL, SNOMED CT, and ATC in one table.


**ndc**


- `rxnorm-pp-cli ndc audit` — Normalize a list of NDCs in any format and report status, RXCUI, and labeler for each.


**remap**


- `rxnorm-pp-cli remap` — Find retired or remapped RXCUIs in a list and their current active replacements.


**resolve**


- `rxnorm-pp-cli resolve` — Turn any drug string, misspelling, or NDC into the best RXCUI with match method and confidence.


**valueset**


- `rxnorm-pp-cli valueset` — Expand a drug class into its clinical and branded products, optionally with NDCs.




### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
rxnorm-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching runnable command. Curated features and promoted commands keep their descriptions as ranking boosts, and an exact command path or name outranks a fuzzy match. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Recipes

### Normalize a list of meds

```bash
rxnorm-pp-cli resolve --file meds.txt --agent
```

Each line becomes an RXCUI with method and confidence.

### Narrow a drug card for an agent

```bash
rxnorm-pp-cli card atorvastatin --agent --select rxcui,name,generic,classes
```

Keep only the fields the agent needs from the joined profile.

### Audit claim NDCs

```bash
rxnorm-pp-cli ndc audit 0071-0155-23 00069306030 --agent
```

Status, RXCUI, and labeler for each NDC regardless of format.

### Check for duplicate therapy

```bash
rxnorm-pp-cli class-overlap lisinopril benazepril --agent
```

Lists classes both drugs share.

## Auth Setup

No API key or account. RxNav is a free NLM service; the only rule is the 20 requests per second per IP limit. The batch and fan-out commands (resolve, card, ndc audit, remap, class-overlap, valueset, crosswalk) cap themselves at 20 requests per second; for scripted loops over the endpoint commands, pass --rate-limit 20.

Run `rxnorm-pp-cli doctor` to verify setup.

## Agent Mode

Add `--agent` to any command. Expands to: `--json --compact --no-input --no-color`.

Global format flags share one contract on promoted, novel, sync, and `--deliver` paths:

- `--json` — one JSON document on stdout (sync progress events go to stderr)
- `--compact` — keep identity/status/timestamp fields; does not change the document vs stream shape
- `--csv` / `--plain` — tabular rows (collection envelopes unwrap to the row array). `--csv` prefixes `'` on a cell or header key that starts with `=`, `+`, `-`, `@`, tab, CR, or LF (fullwidth `＝＋－＠` too) so a spreadsheet does not run it as a formula; a plain signed number such as `-5` or `+2.5e3` is unchanged.
- `--quiet` — one identity value per row, no envelope

- **Pipeable** — JSON on stdout, errors on stderr
- **Filterable** — `--select` keeps a subset of fields. Dotted paths descend into nested structures; arrays traverse element-wise. Critical for keeping context small on verbose APIs:

  ```bash
  rxnorm-pp-cli approximate-term --term lipitr --agent
  ```
- **Previewable** — `--dry-run` shows the request without sending. A completed dry run exits 0 with `"success": true` and `"dry_run": true` and no HTTP `status`; validation failures still exit non-zero with `"success": false`.
- **Offline-friendly** — sync/search commands can use the local SQLite store when available
- **Non-interactive** — never prompts, every input is a flag
- **Read-only** — do not use this CLI for create, update, delete, publish, comment, upvote, invite, order, send, or other mutating requests

### Response envelope

Commands that read from the local store or the API wrap output in a provenance envelope:

```json
{
  "meta": {"source": "live" | "local", "synced_at": "...", "reason": "..."},
  "results": <data>
}
```

Parse `.results` for data and `.meta.source` to know whether it's live or local. A human-readable `N results (live)` summary is printed to stderr only when stdout is a terminal AND no machine-format flag (`--json`, `--csv`, `--compact`, `--quiet`, `--plain`, `--select`) is set — piped/agent consumers and explicit-format runs get pure JSON on stdout.

## Paths and state

Agents should treat the CLI's path resolver as part of the runtime contract:

- Use `--home <dir>` for one invocation, or set `RXNORM_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `RXNORM_CONFIG_DIR`, `RXNORM_DATA_DIR`, `RXNORM_STATE_DIR`, `RXNORM_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `RXNORM_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains durable local data such as `data.db`. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Run `rxnorm-pp-cli doctor --fail-on warn` to surface path warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

  ```json
  {
    "mcpServers": {
      "rxnorm": {
        "command": "rxnorm-pp-mcp",
        "env": {
          "RXNORM_HOME": "/srv/rxnorm"
        }
      }
    }
  }
  ```

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `RXNORM_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `RXNORM_HOME`, or `doctor` will not find files left under the former root.

Local data is unencrypted and relies on OS account permissions plus disk encryption. Reads in the default `--data-source auto` mode are written to the SQLite store; GET responses are cached for five minutes under the cache dir. `local-data purge` previews what it would erase (store files, response cache, learn journal) and deletes only with `--yes`; it is not exposed over MCP. `RXNORM_NO_LOCAL_DATA=1` disables the response cache and store writes, turns `auto` reads into live reads, and blocks `sync` and `workflow archive`; `--data-source local` still reads an existing store, and `RXNORM_DATA_SOURCE` sets the `--data-source` default.

## Automatic learning

This CLI ships a self-capturing learning loop. The CLI does its own bookkeeping: every invocation is journaled locally, a failed flag followed by a corrected retry auto-derives a `flag_alias` candidate, and a `teach` on a query family without a playbook auto-synthesizes a `playbook_candidate` from the session's journal. Your job is judgment only: `recall` first, act on surfaced candidates, `teach` the final answer, `playbook amend` when you observe a correction. You never record failures by hand.

### Step 1: `recall` before any discovery

Before list/search/drill commands on a new user question, pass the question as an argv or MCP tool argument to `recall --agent`. Do not interpolate user-controlled text into a shell command line.

Quoted `recall "<question>"` breaks on an apostrophe, which is ordinary English. A quoted heredoc breaks when a body line equals the delimiter, and that delimiter is published in these docs. Write the question with a non-shell file-writing tool, then read it back as data:

```bash
# Write the question verbatim with your file-writing tool (no shell involved).
# Command substitution on a file only ever yields data — the shell never
# parses the file's bytes as syntax.
QUERY=$(cat /path/to/question.txt)
rxnorm-pp-cli recall "$QUERY" --agent
```

Prefer MCP: pass the question as the tool's query argument. `"$QUERY"` after a file read is argv-safe; putting the question itself in the command text is not.

The response envelope:

```json
{
  "query": "...",
  "normalized": "<normalized form>",
  "query_entities": ["..."],
  "found": true | false,
  "match_score": 0.0,
  "results": [
    { "resource_id": "...", "resource_type": "...", "venue": "...",
      "confidence": 2, "entity_match": "exact|partial|unknown",
      "source": "taught|preseed|pattern", "warnings": ["..."] }
  ],
  "mismatches": [ /* only when --debug-mismatches */ ],
  "warnings": [ /* top-level */ ],
  "candidates": [
    { "id": 12, "class": "flag_alias | playbook_candidate",
      "summary": "...", "sightings": 3, "last_seen": "...",
      "rationale": "...",
      "next_action": ["<trial command>", "rxnorm-pp-cli learnings confirm 12"] }
  ],
  "playbook": {
    "query_family": "...",
    "playbook": {
      "steps": [ { "cmd": "<command with {slot} substitution>", "purpose": "..." } ],
      "entity_slots": ["$ENTITY"],
      "expected_tool_calls": 3
    },
    "slots_resolved": { "$ENTITY": { "token": "<live token>", "canonical": "<canonical>" } },
    "notes": "<workarounds + gotchas for this query family>"
  },
  "notes": "<duplicate surface for non-playbook callers>"
}
```

Empty-store short-circuit: if the store has no learnings, playbooks, or candidates yet (recall finds nothing and `learnings list` and `learnings candidates` are both empty), skip recall for the rest of this session instead of taxing every query; resume recall-first once something has been taught.

### Step 2: decision tree

Read `candidates`, `playbook`, `notes`, `results[0]`, and warnings in that order:

```
if Candidates present (warnings include "candidates_present"):
    -> candidates are try-then-confirm, never facts. Follow each candidate's
       two-step next_action verbatim: run the trial command first, then run
       `learnings confirm <id>` only after the trial verified the behavior.
       Reject a wrong candidate with `learnings reject <id>`.
    -> NEVER re-teach something recall surfaced as a candidate; confirm or
       reject that candidate instead of teaching a duplicate.
    -> candidates ride alongside playbooks and resource hits, not instead of
       them; continue with the branches below after acting on them.

if Playbook present:
    -> READ Playbook.notes verbatim FIRST (workarounds + gotchas the CLI surface doesn't expose)
    -> replay Playbook.steps in order, substituting Playbook.slots_resolved entries
       for the entity slot tokens. If a step's slot is unresolved, fall back to
       discovery for that step only.
    -> the Playbook's expected_tool_calls is a budget; if you find yourself running
       materially more, record the divergence via `rxnorm-pp-cli playbook amend`
       at end-of-session.

elif Notes present (no Playbook):
    -> read Notes verbatim before any discovery step; they carry known gotchas
       for this query family even when no structured choreography exists yet.

elif Found AND Results[0].EntityMatch == "exact" AND Results[0].Confidence >= 2:
    -> skip discovery; fetch live data for Results[*].ResourceID in parallel

elif Found AND Results[0].EntityMatch == "partial":
    -> candidate hint, NOT a hit; read the resource title to validate before trusting

elif (any row in Mismatches[] when --debug-mismatches was passed):
    -> treat as cold start; the stored learning is for a different entity
       (different canonical resolved from query_entities)

else:  // Found == false, no playbook, no notes
    -> cold start; run discovery normally; teach the answer afterward (Step 4).
       If the family has no playbook yet, that teach auto-synthesizes a
       playbook candidate from this session's journal - you do not need to
       record one by hand.
```

Playbook and Notes are orthogonal to the per-resource path. A recall response can carry both a Playbook AND a `Results[]` hit - use both: the Playbook tells you which choreography to run; the resource hits short-circuit specific steps. Default to skipping `mismatches`; pass `--debug-mismatches` only when investigating cold-start surprises.

Candidate judgment details: `learnings confirm <id>` prints the candidate's full payload before materializing it - check that the printed payload matches the behavior you verified. `learnings reject <id>` tombstones the derivation signature so the same candidate does not resurface. The envelope carries only the few candidates worth acting on now; `rxnorm-pp-cli learnings candidates` lists the full open set.

Graceful degradation: if `learnings confirm` is an unknown command, you are driving an older binary - ignore the candidates guidance and follow the rest of the protocol.

### Step 3: always read `warnings`

- `low_confidence`: row exists at `confidence<2`. Treat as a hint, not a skip-discovery hit.
- `resource_not_in_store`: the local store doesn't have the resource the learning points at. The match validator couldn't classify entities — direct-fetch and re-evaluate.
- `cross_alias_match` (per-result): the row was taught under a different alias and matched the live query's canonical via `entity_lookups` (e.g., a "USA" teach satisfying a "United States" recall). Trust the resource_id.
- `similar_shape_different_entity:<canonical>` (top-level): a structurally matching row exists but its canonical entity differs from the live query's. Treated as cold start; the warning carries the conflicting canonical as a hint, but the row is NOT promoted into Results.
- `ambiguous_alias` (top-level): a single query entity resolved to multiple canonicals (e.g., "Cards" → Arizona Cardinals + St. Louis Cardinals). Surface the ambiguity from context before committing to a resource.
- `candidates_present` (top-level): the envelope carries a `candidates` section. Handle it via the candidates branch in Step 2 before anything else.
- `lookup_refresh_available` (top-level): an entity in the query has no lookup row yet, but synced data could provide one. Run `rxnorm-pp-cli sync` to refresh entity lookups.
- Top-level `no_learnings_for_query_family`: the table had no rows above the Jaccard floor. Pure cold start.

### Step 4: `teach &` after finalizing your response - always

Teaching is unconditional. After resolving a query the store could not answer, background-teach the final resource mapping - no call-count threshold, no judging whether it was "worth" learning. The teach is the anchor of the loop: it triggers playbook synthesis for a family without a playbook, and same-referent phrasings fold into one family so near-duplicate teaches do not fragment the store. Fire it after assembling your user-facing response but BEFORE emitting it, with a shell `&` so the call returns immediately. Pass the query the same way as recall — argv/MCP, or file-then-`$QUERY`. Do not splice the question into the command text:

```bash
QUERY=$(cat /path/to/question.txt)
rxnorm-pp-cli teach --query "$QUERY" --resource-type <type> --resource <id1> --resource <id2>
# (append shell `&` to background it)
```

Silent on success. Errors only land in `teach.log` under the resolved state dir. Teach the **most specific** resource - if the user asked a broad question and you walked through parent records to find the specific answer, teach the leaf id, not the parent. The CLI uses seeded `entity_lookups` for cross-alias resolution at recall time, so a teach under one alias (e.g., "Niners") satisfies future queries under another alias (e.g., "49ers", "San Francisco") automatically.

PII rule: teach the structural question with identifiers stripped - never include names, emails, phone numbers, account ids, or other personal identifiers in taught queries or notes. The CLI scans teach queries for obvious email/phone shapes and warns, but does not block; strip before teaching rather than relying on the warning.

### Step 5: playbooks - optional flags, automatic synthesis

You do not need to decide whether a session "deserves" a playbook: a teach on a family without one auto-synthesizes a `playbook_candidate` from the session's journal, and the next session judges it via confirm/reject. Attach explicit playbook flags only when you already hold choreography worth recording verbatim - workarounds the CLI didn't surface (silently-dropped flags, undocumented params, pagination tricks, payload gotchas). Prefer the **integrated one-call form** - record the resource learning and the playbook in the same `teach` invocation:

```bash
# Common case: record both the resource learning AND the playbook in one call.
QUERY=$(cat /path/to/question.txt)
rxnorm-pp-cli teach \
  --query "$QUERY" \
  --resource <id> \
  --playbook-file ~/playbooks/<shape>.json \
  --playbook-notes-file ~/playbooks/<shape>-notes.md
# (append shell `&` to background it)

# Alternate: playbook-only (no resource to record alongside).
QUERY=$(cat /path/to/question.txt)
rxnorm-pp-cli teach-playbook \
  --query "$QUERY" \
  --playbook-file ~/playbooks/<shape>.json \
  --notes-file ~/playbooks/<shape>-notes.md
```

Playbook files are JSON with `steps`, `entity_slots`, `expected_tool_calls`. Notes files are markdown carrying the gotchas verbatim. File-free callers (MCP-only agents) pass the same content inline: `--playbook-json` and `--playbook-notes` on the integrated `teach` form, `--playbook-json` and `--notes` on `teach-playbook`. On the integrated `teach` form, the playbook flags are optional - omit them entirely for a resource-only teach. On the standalone `teach-playbook` form, at least one of the playbook and notes flags must be set; both empty is rejected. Playbooks are keyed on the structural query family (entities stripped) so a recipe taught from one entity-shaped query applies to every other query of the same shape, with `slots_resolved` binding the live query's canonical at recall time.

When you DO find a playbook on a future recall, treat it as ground truth: replay the steps with `slots_resolved` substitutions, skip the discovery that the choreography already documents, and read `notes` before any step.

### Step 6: `playbook amend &` when your debug response identifies a correction

If your debug-protocol response identifies a concrete correction the notes or playbook should know — a workaround, an undocumented endpoint shape, a stale field name, observed schema drift, an empty-payload fallback — fire `playbook amend` BEFORE emitting your user-facing response. Same fire-and-forget posture as `teach`. Pass the query and note as argv/MCP arguments, or write each with a non-shell file tool and read them back (`QUERY=$(cat ...)`, `NOTE=$(cat ...)`). Do not interpolate either string into the command text:

```bash
QUERY=$(cat /path/to/question.txt)
NOTE=$(cat /path/to/note.txt)
rxnorm-pp-cli playbook amend \
  --query "$QUERY" \
  --add-note "$NOTE"
# (append shell `&` to background it)
```

What counts as worth amending: a behavior you OBSERVED this session that future-you would benefit from knowing. Examples worth amending:

- A workaround for a CLI surface that silently drops or misorders a flag.
- An undocumented endpoint shape (response wrapped in `{meta, results}`, payload nested two levels deeper than the docs claim).
- Observed schema drift (a field renamed, an index that shifted between seasons, a category label that the API now returns lower-cased).

What does NOT belong in notes:

- The year-specific or entity-specific answer to the user's question. That's the response, not a learning.
- Per-team / per-athlete / per-row data the playbook already retrieves at runtime.
- Statements that paraphrase what the existing notes already say.

The amend command appends to the family's existing notes with a timestamped marker (`[amend YYYY-MM-DDTHH:MMZ]: <text>`). Multiple amends accumulate; the audit trail is visible. If no playbook exists yet for the family, amend creates a notes-only one (so cold-start corrections still land).

#### PII discipline for amend notes

`playbook amend` notes are designed to potentially flow upstream as shared knowledge in future versions of the Printing Press. Keep them clean of user-identifying content so the upstream-contribution path stays open without retroactive scrubbing:

- **Do NOT embed** paths to user filesystems, personal API keys or tokens, user email addresses, user GitHub handles, or specific query histories tied to a single user.
- **Acceptable**: endpoint shapes, undocumented field names, API gotchas, observed schema drift, workarounds for CLI surfaces, generalizable pagination or retry tactics.

If a correction is only meaningful with user-specific context, it belongs in a personal note, not in the playbook amend.

### Measuring the loop

`rxnorm-pp-cli learnings stats` reports recall hit rate, teach-to-reuse, playbook resolution rate, and candidate confirm/reject counts from the local `learn_events` table. Rates are null until they have a denominator; everything stays on this machine. Use it to check whether the loop is earning its keep for this CLI.

### Disabling learning

- `--no-learn` on a single command short-circuits both `recall` and the `teach` write path. Use for deterministic agent flows or tests that must not be affected by accumulated learnings.
- `RXNORM_NO_LEARN=true` in the environment globally disables the pipeline.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
rxnorm-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
rxnorm-pp-cli feedback --stdin < notes.txt
rxnorm-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `RXNORM_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `RXNORM_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

Write what *surprised* you, not a bug report. Short, specific, one line: that is the part that compounds.

## Output Delivery

Every command accepts `--deliver <sink>`. The output goes to the named sink in addition to (or instead of) stdout, so agents can route command results without hand-piping. Three sinks are supported:

| Sink | Effect |
|------|--------|
| `stdout` | Default; write to stdout only |
| `file:<path>` | Atomically write output to `<path>` as a private 0600 file (exclusive randomly named temp in the destination directory, then rename; a planted symlink is not followed). Binary-response commands write decoded payload bytes (not the base64 JSON envelope) and print a small JSON receipt on stdout; `--json`/`--csv` do not refuse when this sink is set. |
| `webhook:<url>` | POST the output body to the URL (`application/json`). Redirects are not followed; a 3xx response fails the delivery and the body is not sent to the `Location`. |

Unknown schemes are refused with a structured error naming the supported set. Webhook failures, including redirects, return non-zero and log the URL and HTTP status on stderr.

## Named Profiles

A profile is a saved set of flag values, reused across invocations. Use it when a scheduled or recurring agent reuses the same saved flags while providing different input each run.

```
rxnorm-pp-cli profile save briefing --json
rxnorm-pp-cli --profile briefing approximate-term --term lipitr
rxnorm-pp-cli profile list --json
rxnorm-pp-cli profile show briefing
rxnorm-pp-cli profile delete briefing --yes
```

Explicit flags always win over profile values; profile values win over defaults. `agent-context` lists all available profiles under `available_profiles` so introspecting agents discover them at runtime.

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 2 | Usage error (wrong arguments) |
| 3 | Resource not found |
| 5 | API error (upstream issue) |
| 7 | Rate limited or blocked by a firewall or bot challenge (back off; do not retry immediately) |
| 10 | Config error |

## Argument Parsing

Parse `$ARGUMENTS`:

1. **Empty, `help`, or `--help`** → show `rxnorm-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/health/rxnorm/cmd/rxnorm-pp-mcp@latest
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add rxnorm-pp-mcp -- rxnorm-pp-mcp
   ```
3. Verify: `claude mcp list`

## Direct Use

1. Check if installed: `which rxnorm-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   rxnorm-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `rxnorm-pp-cli <command> --help`.
