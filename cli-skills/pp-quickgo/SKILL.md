---
name: pp-quickgo
description: "Gene Ontology terms, annotations, and gene products from EMBL-EBI QuickGO, with name-resolved gene function profiles and term hygiene checks. Trigger phrases: `what does P04637 do`, `GO annotations for a UniProt accession`, `which human genes are involved in apoptosis`, `is this GO term obsolete`, `use quickgo`, `run quickgo-pp-cli`."
author: "Matt Van Horn"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - quickgo-pp-cli
    install:
      - kind: go
        bins: [quickgo-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/health/quickgo/cmd/quickgo-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/health/quickgo/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# QuickGO — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `quickgo-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install quickgo --cli-only
   ```
2. Verify: `quickgo-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/health/quickgo/cmd/quickgo-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Look up GO and ECO terms, walk the ontology, and search GO annotations with every QuickGO filter. On top of the raw API, gene profile resolves term names and groups annotations by aspect, term check cleans obsolete IDs, and term genes turns annotation rows into a distinct gene list.

## When to Use This CLI

Use this CLI to answer what a gene or protein does, which genes carry a GO term, or to look up and walk GO and ECO terms. It is keyless and read-only.

## Anti-triggers

Do not use this CLI for:
- Statistical GO enrichment with p-values; use PANTHER or g:Profiler
- Submitting or editing GO annotations

## Unique Capabilities

### Gene function answers
- **`gene profile`** — See every GO annotation for one or many genes, with term names filled in, one row per gene, term and qualifier, sorted by aspect.

  _Reach for this when asked what a gene or protein list does._

  ```bash
  quickgo-pp-cli gene profile P04637 P38398 --agent
  ```
- **`term genes`** — List the distinct reviewed genes annotated to a GO term and its descendants in a taxon, ranked by annotation count.

  _Use for which genes do X questions._

  ```bash
  quickgo-pp-cli term genes GO:0008630 --taxon 9606 --agent
  ```
- **`gene shared`** — Rank the directly annotated GO terms shared by at least N genes in a set (counts only, no enrichment statistics).

  _Use to find the common biology in a hit list._

  ```bash
  quickgo-pp-cli gene shared P04637 P38398 Q00987 --min 2 --agent
  ```
- **`gene evidence`** — Count experimental, author, curator, electronic and unclassified annotations per gene.

  _Use to judge how well supported a gene's annotations are._

  ```bash
  quickgo-pp-cli gene evidence P04637 --agent
  ```
- **`gene slim`** — Count each gene's annotations against the generic GO slim.

  _Use for a coarse, comparable functional summary._

  ```bash
  quickgo-pp-cli gene slim P04637 --agent
  ```

### Ontology hygiene
- **`term check`** — Find obsolete or secondary GO IDs in a term list and get the replacement IDs.

  _Use before trusting an old GO term list from a paper or pipeline._

  ```bash
  quickgo-pp-cli term check GO:0000004 GO:0006915 --agent
  ```
- **`term lineage`** — List a term's named ancestors from the root down with depth, or only the ancestors two terms share.

  _Use to place a GO term in context or compare two terms._

  ```bash
  quickgo-pp-cli term lineage GO:0006915 --agent
  ```

## Command Reference

**ae** — Manage ae

- `quickgo-pp-cli ae relations` — Set of available relations, and their relationship to each other.
- `quickgo-pp-cli ae validate` — whether a given extension is valid or not, and, if not, why not

**annotation** — GO annotations

- `quickgo-pp-cli annotation coterms` — Terms that co-occur with a GO term in annotations
- `quickgo-pp-cli annotation search` — Search GO annotations by gene product, GO term, evidence, taxon and more
- `quickgo-pp-cli annotation stats` — Annotation statistics (counts by reference, GO term, evidence, taxon, assignedBy) for a filter

**eco** — Manage eco

- `quickgo-pp-cli eco ancestors` — Retrieves the ancestors of specified ECO terms
- `quickgo-pp-cli eco chart-coords` — Retrieves coordinate information about terms within the PNG chart from the chart sub-resource
- `quickgo-pp-cli eco children` — Retrieves the children of specified ECO terms
- `quickgo-pp-cli eco complete` — Get complete information about a (CSV) list of terms based on their ids
- `quickgo-pp-cli eco constraints` — If possible, response fields include: id, isObsolete, name, definition, taxonConstraints, blacklist.
- `quickgo-pp-cli eco descendants` — Retrieves the descendants of specified ECO terms
- `quickgo-pp-cli eco graph` — Fetches a sub-graph of the ontology
- `quickgo-pp-cli eco guidelines` — If possible, response fields include: id, isObsolete, name, definition, comment, annotationGuidelines.
- `quickgo-pp-cli eco history` — If possible, response fields include: id, isObsolete, name, definition, history.
- `quickgo-pp-cli eco list` — Get information on all terms and page through the results
- `quickgo-pp-cli eco paths` — Retrieves the paths between two specified sets of ECO terms.
- `quickgo-pp-cli eco search` — If possible, response fields include: id, name, isObsolete, aspect (for GO)
- `quickgo-pp-cli eco secondary-ids` — Get secondary ids for given (CSV) list of ids.
- `quickgo-pp-cli eco terms` — If possible, response fields include: id, isObsolete, name, definition, ancestors, synonyms, comment, aspect (for GO)
- `quickgo-pp-cli eco xontology-relations` — If possible, response fields include: id, isObsolete, name, definition, comment, xRelations.
- `quickgo-pp-cli eco xrefs` — If possible, response fields include: id, isObsolete, name, definition, comment, xRefs.

**geneproduct** — Manage geneproduct

- `quickgo-pp-cli geneproduct get` — Retrieves details about a list of gene product IDs specified in CSV format
- `quickgo-pp-cli geneproduct search` — Searches the gene product data-set for a specified value

**go** — Manage go

- `quickgo-pp-cli go about` — Get meta-data information about the gene ontology service
- `quickgo-pp-cli go ancestors` — Retrieves the ancestors of specified GO terms
- `quickgo-pp-cli go chart-coords` — Retrieves coordinate information about terms within the PNG chart from the chart sub-resource
- `quickgo-pp-cli go children` — Retrieves the children of specified GO terms
- `quickgo-pp-cli go complete` — Get complete information about a (CSV) list of terms based on their ids
- `quickgo-pp-cli go constraints` — If possible, response fields include: id, isObsolete, name, definition, taxonConstraints, blacklist.
- `quickgo-pp-cli go descendants` — Retrieves the descendants of specified GO terms
- `quickgo-pp-cli go graph` — Fetches a sub-graph of the ontology
- `quickgo-pp-cli go guidelines` — If possible, response fields include: id, isObsolete, name, definition, comment, annotationGuidelines.
- `quickgo-pp-cli go history` — If possible, response fields include: id, isObsolete, name, definition, history.
- `quickgo-pp-cli go list` — Get information on all terms and page through the results
- `quickgo-pp-cli go paths` — Retrieves the paths between two specified sets of GO terms.
- `quickgo-pp-cli go search` — If possible, response fields include: id, name, isObsolete, aspect (for GO)
- `quickgo-pp-cli go secondary-ids` — Get secondary ids for given (CSV) list of ids.
- `quickgo-pp-cli go slim` — Gets slimming information for the provided slim-set, where the slims can be reached only via the provided relationships
- `quickgo-pp-cli go terms` — If possible, response fields include: id, isObsolete, name, definition, ancestors, synonyms, comment, aspect (for GO)
- `quickgo-pp-cli go xontology-relations` — If possible, response fields include: id, isObsolete, name, definition, comment, xRelations.
- `quickgo-pp-cli go xrefs` — If possible, response fields include: id, isObsolete, name, definition, comment, xRefs.


**gene**


- `quickgo-pp-cli gene profile` — See every GO annotation for one or many genes, with term names filled in, one row per gene, term and qualifier, sorted by aspect.

- `quickgo-pp-cli gene shared` — Rank the directly annotated GO terms shared by at least N genes in a set (counts only, no enrichment statistics).

- `quickgo-pp-cli gene evidence` — Count experimental, author, curator, electronic and unclassified annotations per gene.

- `quickgo-pp-cli gene slim` — Count each gene's annotations against the generic GO slim.


**term**


- `quickgo-pp-cli term check` — Find obsolete or secondary GO IDs in a term list and get the replacement IDs.

- `quickgo-pp-cli term lineage` — List a term's named ancestors from the root down with depth, or only the ancestors two terms share.

- `quickgo-pp-cli term genes` — List the distinct reviewed genes annotated to a GO term and its descendants in a taxon, ranked by annotation count.




### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
quickgo-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching runnable command. Curated features and promoted commands keep their descriptions as ranking boosts, and an exact command path or name outranks a fuzzy match. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Recipes

### Function of a hit list

```bash
quickgo-pp-cli gene profile P04637 P38398 --agent --select gene,aspect,go_id,go_name
```

Name-resolved annotations for two genes, trimmed to the fields an agent needs.

### Clean an old term list

```bash
quickgo-pp-cli term check GO:0000004 GO:0006915
```

Flags obsolete IDs and suggests replacements.

### Shared biology

```bash
quickgo-pp-cli gene shared P04637 P38398 Q00987 --min 2
```

Terms at least two genes share.

## Auth Setup

No authentication. QuickGO is a free, keyless EMBL-EBI service.

Run `quickgo-pp-cli doctor` to verify setup.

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
  quickgo-pp-cli annotation search --gene-product-id P04637 --agent --select results.goId,results.goEvidence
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

- Use `--home <dir>` for one invocation, or set `QUICKGO_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `QUICKGO_CONFIG_DIR`, `QUICKGO_DATA_DIR`, `QUICKGO_STATE_DIR`, `QUICKGO_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `QUICKGO_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains durable local data such as `data.db`. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Run `quickgo-pp-cli doctor --fail-on warn` to surface path warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

  ```json
  {
    "mcpServers": {
      "quickgo": {
        "command": "quickgo-pp-mcp",
        "env": {
          "QUICKGO_HOME": "/srv/quickgo"
        }
      }
    }
  }
  ```

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `QUICKGO_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `QUICKGO_HOME`, or `doctor` will not find files left under the former root.

Local data is unencrypted and relies on OS account permissions plus disk encryption. Reads in the default `--data-source auto` mode are written to the SQLite store; GET responses are cached for five minutes under the cache dir. `local-data purge` previews what it would erase (store files, response cache, learn journal) and deletes only with `--yes`; it is not exposed over MCP. `QUICKGO_NO_LOCAL_DATA=1` disables the response cache and store writes, turns `auto` reads into live reads, and blocks `sync` and `workflow archive`; `--data-source local` still reads an existing store, and `QUICKGO_DATA_SOURCE` sets the `--data-source` default.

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
quickgo-pp-cli recall "$QUERY" --agent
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
      "next_action": ["<trial command>", "quickgo-pp-cli learnings confirm 12"] }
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
       materially more, record the divergence via `quickgo-pp-cli playbook amend`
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

Candidate judgment details: `learnings confirm <id>` prints the candidate's full payload before materializing it - check that the printed payload matches the behavior you verified. `learnings reject <id>` tombstones the derivation signature so the same candidate does not resurface. The envelope carries only the few candidates worth acting on now; `quickgo-pp-cli learnings candidates` lists the full open set.

Graceful degradation: if `learnings confirm` is an unknown command, you are driving an older binary - ignore the candidates guidance and follow the rest of the protocol.

### Step 3: always read `warnings`

- `low_confidence`: row exists at `confidence<2`. Treat as a hint, not a skip-discovery hit.
- `resource_not_in_store`: the local store doesn't have the resource the learning points at. The match validator couldn't classify entities — direct-fetch and re-evaluate.
- `cross_alias_match` (per-result): the row was taught under a different alias and matched the live query's canonical via `entity_lookups` (e.g., a "USA" teach satisfying a "United States" recall). Trust the resource_id.
- `similar_shape_different_entity:<canonical>` (top-level): a structurally matching row exists but its canonical entity differs from the live query's. Treated as cold start; the warning carries the conflicting canonical as a hint, but the row is NOT promoted into Results.
- `ambiguous_alias` (top-level): a single query entity resolved to multiple canonicals (e.g., "Cards" → Arizona Cardinals + St. Louis Cardinals). Surface the ambiguity from context before committing to a resource.
- `candidates_present` (top-level): the envelope carries a `candidates` section. Handle it via the candidates branch in Step 2 before anything else.
- `lookup_refresh_available` (top-level): an entity in the query has no lookup row yet, but synced data could provide one. Run `quickgo-pp-cli sync` to refresh entity lookups.
- Top-level `no_learnings_for_query_family`: the table had no rows above the Jaccard floor. Pure cold start.

### Step 4: `teach &` after finalizing your response - always

Teaching is unconditional. After resolving a query the store could not answer, background-teach the final resource mapping - no call-count threshold, no judging whether it was "worth" learning. The teach is the anchor of the loop: it triggers playbook synthesis for a family without a playbook, and same-referent phrasings fold into one family so near-duplicate teaches do not fragment the store. Fire it after assembling your user-facing response but BEFORE emitting it, with a shell `&` so the call returns immediately. Pass the query the same way as recall — argv/MCP, or file-then-`$QUERY`. Do not splice the question into the command text:

```bash
QUERY=$(cat /path/to/question.txt)
quickgo-pp-cli teach --query "$QUERY" --resource-type <type> --resource <id1> --resource <id2>
# (append shell `&` to background it)
```

Silent on success. Errors only land in `teach.log` under the resolved state dir. Teach the **most specific** resource - if the user asked a broad question and you walked through parent records to find the specific answer, teach the leaf id, not the parent. The CLI uses seeded `entity_lookups` for cross-alias resolution at recall time, so a teach under one alias (e.g., "Niners") satisfies future queries under another alias (e.g., "49ers", "San Francisco") automatically.

PII rule: teach the structural question with identifiers stripped - never include names, emails, phone numbers, account ids, or other personal identifiers in taught queries or notes. The CLI scans teach queries for obvious email/phone shapes and warns, but does not block; strip before teaching rather than relying on the warning.

### Step 5: playbooks - optional flags, automatic synthesis

You do not need to decide whether a session "deserves" a playbook: a teach on a family without one auto-synthesizes a `playbook_candidate` from the session's journal, and the next session judges it via confirm/reject. Attach explicit playbook flags only when you already hold choreography worth recording verbatim - workarounds the CLI didn't surface (silently-dropped flags, undocumented params, pagination tricks, payload gotchas). Prefer the **integrated one-call form** - record the resource learning and the playbook in the same `teach` invocation:

```bash
# Common case: record both the resource learning AND the playbook in one call.
QUERY=$(cat /path/to/question.txt)
quickgo-pp-cli teach \
  --query "$QUERY" \
  --resource <id> \
  --playbook-file ~/playbooks/<shape>.json \
  --playbook-notes-file ~/playbooks/<shape>-notes.md
# (append shell `&` to background it)

# Alternate: playbook-only (no resource to record alongside).
QUERY=$(cat /path/to/question.txt)
quickgo-pp-cli teach-playbook \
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
quickgo-pp-cli playbook amend \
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

`quickgo-pp-cli learnings stats` reports recall hit rate, teach-to-reuse, playbook resolution rate, and candidate confirm/reject counts from the local `learn_events` table. Rates are null until they have a denominator; everything stays on this machine. Use it to check whether the loop is earning its keep for this CLI.

### Disabling learning

- `--no-learn` on a single command short-circuits both `recall` and the `teach` write path. Use for deterministic agent flows or tests that must not be affected by accumulated learnings.
- `QUICKGO_NO_LEARN=true` in the environment globally disables the pipeline.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
quickgo-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
quickgo-pp-cli feedback --stdin < notes.txt
quickgo-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `QUICKGO_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `QUICKGO_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

Write what *surprised* you, not a bug report. Short, specific, one line: that is the part that compounds.

## Output Delivery

Every command accepts `--deliver <sink>`. The output goes to the named sink in addition to (or instead of) stdout, so agents can route command results without hand-piping. These sinks are supported:

| Sink | Effect |
|------|--------|
| `stdout` | Default; write to stdout only |
| `file:<path>` | Atomically write output to `<path>` as a private 0600 file (exclusive randomly named temp in the destination directory, then rename; a planted symlink is not followed). Binary-response commands write decoded payload bytes (not the base64 JSON envelope) and print a small JSON receipt on stdout; `--json`/`--csv` do not refuse when this sink is set. |
| `webhook:<url>` | POST the output body to the URL (`application/json`). Redirects are not followed; a 3xx response fails the delivery and the body is not sent to the `Location`. |

Unknown schemes are refused with a structured error naming the supported set. Webhook failures, including redirects, return non-zero and log the URL and HTTP status on stderr.

## Named Profiles

A profile is a saved set of flag values, reused across invocations. Use it when a scheduled or recurring agent reuses the same saved flags while providing different input each run.

```
quickgo-pp-cli profile save briefing --json
quickgo-pp-cli --profile briefing annotation search
quickgo-pp-cli profile list --json
quickgo-pp-cli profile show briefing
quickgo-pp-cli profile delete briefing --yes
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

1. **Empty, `help`, or `--help`** → show `quickgo-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/health/quickgo/cmd/quickgo-pp-mcp@latest
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add quickgo-pp-mcp -- quickgo-pp-mcp
   ```
3. Verify: `claude mcp list`

## Direct Use

1. Check if installed: `which quickgo-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   quickgo-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `quickgo-pp-cli <command> --help`.
