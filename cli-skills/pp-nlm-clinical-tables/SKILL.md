---
name: pp-nlm-clinical-tables
description: "Free text to ICD-10, LOINC, RxTerms, HPO and more, with named fields instead of positional arrays. Trigger phrases: `look up ICD-10 code`, `find the LOINC code for`, `what code system is this code`, `RXCUI for this drug`, `use nlm-clinical-tables`, `run nlm-clinical-tables-pp-cli`."
author: "Matt Van Horn"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - nlm-clinical-tables-pp-cli
    install:
      - kind: go
        bins: [nlm-clinical-tables-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/cmd/nlm-clinical-tables-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/health/nlm-clinical-tables/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# NLM Clinical Tables — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `nlm-clinical-tables-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install nlm-clinical-tables --cli-only
   ```
2. Verify: `nlm-clinical-tables-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/cmd/nlm-clinical-tables-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Search any NLM Clinical Table Search Service table with the shared terms, q, and paging parameters and get named records back. On top: cross-table find, batch resolve of code lists, code-system identify, LOINC answer lists, RxTerms strength rows, and value-set pulls that warn on truncation.

## When to Use This CLI

Use this CLI when an agent or script needs to turn free text into standard clinical codes, name or validate codes, or pull LOINC answer lists and RxTerms strengths. It covers ICD-10-CM, ICD-11, ICD-9-CM, LOINC, RxTerms, HPO, HCPCS, UCUM, NPI, and genomics tables from one keyless NLM service.

## Anti-triggers

Do not use this CLI for:
- Billing-grade ICD-9 to ICD-10 mapping (use CMS GEMs)
- Full RxNorm graph navigation (use the RxNorm API)
- Writing to any clinical system

## Unique Capabilities

### Free text to codes
- **`find`** — Search one phrase across ICD-10-CM, ICD-11, conditions, HPO, LOINC, and RxTerms at once, with hits grouped by table.

  _Reach for this when you have free text and do not know which code system it belongs to._

  ```bash
  nlm-clinical-tables-pp-cli find "type 2 diabetes" --agent
  ```
- **`tables`** — List every table with its API version, code field, default display and search fields, and extra fields.

  _Check this before querying an unfamiliar table so you pass valid field names._

  ```bash
  nlm-clinical-tables-pp-cli tables icd10cm --agent
  ```

### Code validation
- **`resolve`** — Name and validate one or many codes from args, stdin, or a CSV column, flagging unknown codes.

  _Use it to validate a claims column or name a list of codes in one call instead of one request per code._

  ```bash
  nlm-clinical-tables-pp-cli resolve icd10cm E11.9 I10 E119 --agent
  ```
- **`identify`** — Tell which code system a bare code belongs to and what it means.

  _Use it when an agent sees a code without a system label._

  ```bash
  nlm-clinical-tables-pp-cli identify 2345-7 HP:0001250 E11.9 --agent
  ```
- **`codeset`** — Pull a complete, deduplicated list of codes under a prefix or matching terms, with a warning when results are truncated.

  _Use it to build cohort or value-set code lists without silent truncation._

  ```bash
  nlm-clinical-tables-pp-cli codeset icd10cm --prefix E11 --agent
  ```
- **`crosswalk`** — Map a legacy ICD-9 code or consumer condition name to suggested ICD-10-CM codes.

  _Use it for legacy data migration; it is a suggestion source, not CMS GEMs._

  ```bash
  nlm-clinical-tables-pp-cli crosswalk 250.00 --agent
  ```

### Form and order building
- **`loinc expand`** — Go from a question phrase or LOINC number to the code plus its answer list in one step.

  _Use it when building forms that need coded answer lists._

  ```bash
  nlm-clinical-tables-pp-cli loinc expand 45592-3 --agent
  ```
- **`rxterms expand`** — Get one row per strength and form with its RXCUI for a drug name.

  _Use it to fill medication pick-lists or map a drug name to RXCUIs._

  ```bash
  nlm-clinical-tables-pp-cli rxterms expand lipitor --agent
  ```

## Command Reference

**conditions** — Consumer-friendly medical conditions with ICD crosswalk fields

- `nlm-clinical-tables-pp-cli conditions` — Search Consumer-friendly medical conditions with ICD crosswalk fields

**cosmic** — COSMIC somatic mutations

- `nlm-clinical-tables-pp-cli cosmic` — Search COSMIC somatic mutations

**cosmic-struct** — COSMIC structural genomic rearrangements

- `nlm-clinical-tables-pp-cli cosmic-struct` — Search COSMIC structural genomic rearrangements

**cytogenetic-locs** — Cytogenetic band locations

- `nlm-clinical-tables-pp-cli cytogenetic-locs` — Search Cytogenetic band locations

**dbvar** — dbVar germline structural variants

- `nlm-clinical-tables-pp-cli dbvar` — Search dbVar germline structural variants

**disease-names** — Genetic disease names (MedGen)

- `nlm-clinical-tables-pp-cli disease-names` — Search Genetic disease names (MedGen)

**drug-ingredients** — Prescribable drug ingredients from RxTerms

- `nlm-clinical-tables-pp-cli drug-ingredients` — Search Prescribable drug ingredients from RxTerms

**genes** — HGNC human gene nomenclature

- `nlm-clinical-tables-pp-cli genes` — Search HGNC human gene nomenclature

**hcpcs** — HCPCS Level II procedure and supply codes

- `nlm-clinical-tables-pp-cli hcpcs` — Search HCPCS Level II procedure and supply codes

**hla** — HLA alleles

- `nlm-clinical-tables-pp-cli hla` — Search HLA alleles

**hpo** — Human Phenotype Ontology terms

- `nlm-clinical-tables-pp-cli hpo` — Search Human Phenotype Ontology terms

**icd10cm** — ICD-10-CM diagnosis codes (US clinical modification)

- `nlm-clinical-tables-pp-cli icd10cm` — Search ICD-10-CM diagnosis codes (US clinical modification)

**icd11** — ICD-11 codes (WHO)

- `nlm-clinical-tables-pp-cli icd11` — Search ICD-11 codes (WHO)

**icd9cm-dx** — ICD-9-CM diagnosis codes (legacy)

- `nlm-clinical-tables-pp-cli icd9cm-dx` — Search ICD-9-CM diagnosis codes (legacy)

**icd9cm-sg** — ICD-9-CM procedure codes (legacy)

- `nlm-clinical-tables-pp-cli icd9cm-sg` — Search ICD-9-CM procedure codes (legacy)

**loinc** — LOINC questions, forms, answer lists and form definitions

- `nlm-clinical-tables-pp-cli loinc answers` — Get the answer list for a LOINC question
- `nlm-clinical-tables-pp-cli loinc form` — Get the LHC-Forms definition for a LOINC form
- `nlm-clinical-tables-pp-cli loinc search` — Search LOINC questions and forms

**ncbi-genes** — NCBI Gene records

- `nlm-clinical-tables-pp-cli ncbi-genes` — Search NCBI Gene records

**npi-idv** — NPI records for individual providers

- `nlm-clinical-tables-pp-cli npi-idv` — Search NPI records for individual providers

**npi-org** — NPI records for organizations

- `nlm-clinical-tables-pp-cli npi-org` — Search NPI records for organizations

**procedures** — Major surgeries and implants

- `nlm-clinical-tables-pp-cli procedures` — Search Major surgeries and implants

**refseqs** — NCBI RefSeq transcripts

- `nlm-clinical-tables-pp-cli refseqs` — Search NCBI RefSeq transcripts

**rxterms** — RxTerms drug names with strengths, forms and RXCUIs

- `nlm-clinical-tables-pp-cli rxterms` — Search RxTerms drug names with strengths, forms and RXCUIs

**snps** — dbSNP variants (rsIDs, GRCh38 positions)

- `nlm-clinical-tables-pp-cli snps` — Search dbSNP variants (rsIDs, GRCh38 positions)

**star-alleles** — PharmVar star alleles

- `nlm-clinical-tables-pp-cli star-alleles` — Search PharmVar star alleles

**ucum** — UCUM units of measure

- `nlm-clinical-tables-pp-cli ucum` — Search UCUM units of measure

**variants** — ClinVar variants

- `nlm-clinical-tables-pp-cli variants` — Search ClinVar variants


**codeset**


- `nlm-clinical-tables-pp-cli codeset` — Pull a complete, deduplicated list of codes under a prefix or matching terms, with a warning when results are truncated.


**crosswalk**


- `nlm-clinical-tables-pp-cli crosswalk` — Map a legacy ICD-9 code or consumer condition name to suggested ICD-10-CM codes.


**find**


- `nlm-clinical-tables-pp-cli find` — Search one phrase across ICD-10-CM, ICD-11, conditions, HPO, LOINC, and RxTerms at once, with hits grouped by table.


**identify**


- `nlm-clinical-tables-pp-cli identify` — Tell which code system a bare code belongs to and what it means.


**loinc**


- `nlm-clinical-tables-pp-cli loinc expand` — Go from a question phrase or LOINC number to the code plus its answer list in one step.


**resolve**


- `nlm-clinical-tables-pp-cli resolve` — Name and validate one or many codes from args, stdin, or a CSV column, flagging unknown codes.


**rxterms**


- `nlm-clinical-tables-pp-cli rxterms expand` — Get one row per strength and form with its RXCUI for a drug name.


**tables**


- `nlm-clinical-tables-pp-cli tables` — List every table with its API version, code field, default display and search fields, and extra fields.




### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
nlm-clinical-tables-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching runnable command. Curated features and promoted commands keep their descriptions as ranking boosts, and an exact command path or name outranks a fuzzy match. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Recipes

### Validate a claims column

```bash
nlm-clinical-tables-pp-cli resolve icd10cm --file claims.csv --column dx --fail-on-unknown
```

Names every code in the dx column and exits non-zero if any is unknown.

### Narrow a big search to codes and names

```bash
nlm-clinical-tables-pp-cli icd10cm --terms diabetes --max-list 50 --agent --select items.code,items.name
```

Keeps only the fields an agent needs.

### Question plus answers for a form

```bash
nlm-clinical-tables-pp-cli loinc expand "pain severity" --max 2
```

Finds LOINC questions and inlines their answer lists.

### Drug strengths and RXCUIs

```bash
nlm-clinical-tables-pp-cli rxterms expand metformin
```

One row per strength and form with its RXCUI.

## Auth Setup

No authentication required.

Run `nlm-clinical-tables-pp-cli doctor` to verify setup.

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
  nlm-clinical-tables-pp-cli conditions --terms asthma --agent --select items.code,items.consumer_name
  ```
- **Previewable** — `--dry-run` shows the request without sending. A completed dry run exits 0 with `"success": true` and `"dry_run": true` and no HTTP `status`; validation failures still exit non-zero with `"success": false`.
- **Local cache** — successful reads are cached to the local SQLite store; this API has no syncable tables, so `sync`, `export`, and `workflow archive` have nothing to pull
- **Non-interactive** — never prompts, every input is a flag
- **Read-only** — do not use this CLI for create, update, delete, publish, comment, upvote, invite, order, send, or other mutating requests

### Response envelope

Commands that read from the local store or the API wrap output in a provenance envelope:

```json
{
  "meta": {"source": "live" | "local" | "computed", "synced_at": "...", "reason": "..."},
  "results": <data>
}
```

Parse `.results` for data and `.meta.source` to know whether it's live or local. A human-readable `N results (live)` summary is printed to stderr only when stdout is a terminal AND no machine-format flag (`--json`, `--csv`, `--compact`, `--quiet`, `--plain`, `--select`) is set — piped/agent consumers and explicit-format runs get pure JSON on stdout.

## Paths and state

Agents should treat the CLI's path resolver as part of the runtime contract:

- Use `--home <dir>` for one invocation, or set `NLM_CLINICAL_TABLES_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `NLM_CLINICAL_TABLES_CONFIG_DIR`, `NLM_CLINICAL_TABLES_DATA_DIR`, `NLM_CLINICAL_TABLES_STATE_DIR`, `NLM_CLINICAL_TABLES_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `NLM_CLINICAL_TABLES_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains durable local data such as `data.db`. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Run `nlm-clinical-tables-pp-cli doctor --fail-on warn` to surface path warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

  ```json
  {
    "mcpServers": {
      "nlm-clinical-tables": {
        "command": "nlm-clinical-tables-pp-mcp",
        "env": {
          "NLM_CLINICAL_TABLES_HOME": "/srv/nlm-clinical-tables"
        }
      }
    }
  }
  ```

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `NLM_CLINICAL_TABLES_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `NLM_CLINICAL_TABLES_HOME`, or `doctor` will not find files left under the former root.

Local data is unencrypted and relies on OS account permissions plus disk encryption. Reads in the default `--data-source auto` mode are written to the SQLite store; GET responses are cached for five minutes under the cache dir. `local-data purge` previews what it would erase (store files, response cache, learn journal) and deletes only with `--yes`; it is not exposed over MCP. `NLM_CLINICAL_TABLES_NO_LOCAL_DATA=1` disables the response cache and store writes, turns `auto` reads into live reads, and blocks `sync` and `workflow archive`; `--data-source local` still reads an existing store, and `NLM_CLINICAL_TABLES_DATA_SOURCE` sets the `--data-source` default.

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
nlm-clinical-tables-pp-cli recall "$QUERY" --agent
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
      "next_action": ["<trial command>", "nlm-clinical-tables-pp-cli learnings confirm 12"] }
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
       materially more, record the divergence via `nlm-clinical-tables-pp-cli playbook amend`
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

Candidate judgment details: `learnings confirm <id>` prints the candidate's full payload before materializing it - check that the printed payload matches the behavior you verified. `learnings reject <id>` tombstones the derivation signature so the same candidate does not resurface. The envelope carries only the few candidates worth acting on now; `nlm-clinical-tables-pp-cli learnings candidates` lists the full open set.

Graceful degradation: if `learnings confirm` is an unknown command, you are driving an older binary - ignore the candidates guidance and follow the rest of the protocol.

### Step 3: always read `warnings`

- `low_confidence`: row exists at `confidence<2`. Treat as a hint, not a skip-discovery hit.
- `resource_not_in_store`: the local store doesn't have the resource the learning points at. The match validator couldn't classify entities — direct-fetch and re-evaluate.
- `cross_alias_match` (per-result): the row was taught under a different alias and matched the live query's canonical via `entity_lookups` (e.g., a "T2DM" teach satisfying a "type 2 diabetes" recall). Trust the resource_id.
- `similar_shape_different_entity:<canonical>` (top-level): a structurally matching row exists but its canonical entity differs from the live query's. Treated as cold start; the warning carries the conflicting canonical as a hint, but the row is NOT promoted into Results.
- `ambiguous_alias` (top-level): a single query entity resolved to multiple canonicals (e.g., "MS" → multiple sclerosis + mitral stenosis). Surface the ambiguity from context before committing to a resource.
- `candidates_present` (top-level): the envelope carries a `candidates` section. Handle it via the candidates branch in Step 2 before anything else.
- `lookup_refresh_available` (top-level): an entity in the query has no lookup row yet. This API has no syncable tables, so resolve it with a live command such as `find` or `identify` and teach the result.
- Top-level `no_learnings_for_query_family`: the table had no rows above the Jaccard floor. Pure cold start.

### Step 4: `teach &` after finalizing your response - always

Teaching is unconditional. After resolving a query the store could not answer, background-teach the final resource mapping - no call-count threshold, no judging whether it was "worth" learning. The teach is the anchor of the loop: it triggers playbook synthesis for a family without a playbook, and same-referent phrasings fold into one family so near-duplicate teaches do not fragment the store. Fire it after assembling your user-facing response but BEFORE emitting it, with a shell `&` so the call returns immediately. Pass the query the same way as recall — argv/MCP, or file-then-`$QUERY`. Do not splice the question into the command text:

```bash
QUERY=$(cat /path/to/question.txt)
nlm-clinical-tables-pp-cli teach --query "$QUERY" --resource-type <type> --resource <id1> --resource <id2>
# (append shell `&` to background it)
```

Silent on success. Errors only land in `teach.log` under the resolved state dir. Teach the **most specific** resource - if the user asked a broad question and you walked through parent records to find the specific answer, teach the leaf id, not the parent. The CLI uses seeded `entity_lookups` for cross-alias resolution at recall time, so a teach under one alias (e.g., "Lipitor") satisfies future queries under another alias (e.g., "atorvastatin") automatically.

PII rule: teach the structural question with identifiers stripped - never include names, emails, phone numbers, account ids, or other personal identifiers in taught queries or notes. The CLI scans teach queries for obvious email/phone shapes and warns, but does not block; strip before teaching rather than relying on the warning.

### Step 5: playbooks - optional flags, automatic synthesis

You do not need to decide whether a session "deserves" a playbook: a teach on a family without one auto-synthesizes a `playbook_candidate` from the session's journal, and the next session judges it via confirm/reject. Attach explicit playbook flags only when you already hold choreography worth recording verbatim - workarounds the CLI didn't surface (silently-dropped flags, undocumented params, pagination tricks, payload gotchas). Prefer the **integrated one-call form** - record the resource learning and the playbook in the same `teach` invocation:

```bash
# Common case: record both the resource learning AND the playbook in one call.
QUERY=$(cat /path/to/question.txt)
nlm-clinical-tables-pp-cli teach \
  --query "$QUERY" \
  --resource <id> \
  --playbook-file ~/playbooks/<shape>.json \
  --playbook-notes-file ~/playbooks/<shape>-notes.md
# (append shell `&` to background it)

# Alternate: playbook-only (no resource to record alongside).
QUERY=$(cat /path/to/question.txt)
nlm-clinical-tables-pp-cli teach-playbook \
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
nlm-clinical-tables-pp-cli playbook amend \
  --query "$QUERY" \
  --add-note "$NOTE"
# (append shell `&` to background it)
```

What counts as worth amending: a behavior you OBSERVED this session that future-you would benefit from knowing. Examples worth amending:

- A workaround for a CLI surface that silently drops or misorders a flag.
- An undocumented endpoint shape (response wrapped in `{meta, results}`, payload nested two levels deeper than the docs claim).
- Observed schema drift (a field renamed, a field renamed between table versions, a category label that the API now returns lower-cased).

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

`nlm-clinical-tables-pp-cli learnings stats` reports recall hit rate, teach-to-reuse, playbook resolution rate, and candidate confirm/reject counts from the local `learn_events` table. Rates are null until they have a denominator; everything stays on this machine. Use it to check whether the loop is earning its keep for this CLI.

### Disabling learning

- `--no-learn` on a single command short-circuits both `recall` and the `teach` write path. Use for deterministic agent flows or tests that must not be affected by accumulated learnings.
- `NLM_CLINICAL_TABLES_NO_LEARN=true` in the environment globally disables the pipeline.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
nlm-clinical-tables-pp-cli feedback "codeset icd10cm --prefix E11 warned truncated at 7500"
nlm-clinical-tables-pp-cli feedback --stdin < notes.txt
nlm-clinical-tables-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `NLM_CLINICAL_TABLES_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `NLM_CLINICAL_TABLES_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

Write what *surprised* you, not a bug report. Short, specific, one line: that is the part that compounds.

## Output Delivery

Every command accepts `--deliver <sink>`. The output goes to the named sink in addition to (or instead of) stdout, so agents can route command results without hand-piping. Four sinks are supported:

| Sink | Effect |
|------|--------|
| `stdout` | Default; write to stdout only |
| `file:<path>` | Atomically write output to `<path>` as a private 0600 file (exclusive randomly named temp in the destination directory, then rename; a planted symlink is not followed). Binary-response commands write decoded payload bytes (not the base64 JSON envelope) and print a small JSON receipt on stdout; `--json`/`--csv` do not refuse when this sink is set. |
| `spacefast:<name>` | Publish the output as a web page via Spacefast |
| `webhook:<url>` | POST the output body to the URL (`application/json`). Redirects are not followed; a 3xx response fails the delivery and the body is not sent to the `Location`. |

Unknown schemes are refused with a structured error naming the supported set. Webhook failures, including redirects, return non-zero and log the URL and HTTP status on stderr.

## Named Profiles

A profile is a saved set of flag values, reused across invocations. Use it when a scheduled or recurring agent reuses the same saved flags while providing different input each run.

```
nlm-clinical-tables-pp-cli profile save briefing --json
nlm-clinical-tables-pp-cli --profile briefing conditions --terms asthma
nlm-clinical-tables-pp-cli profile list --json
nlm-clinical-tables-pp-cli profile show briefing
nlm-clinical-tables-pp-cli profile delete briefing --yes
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

1. **Empty, `help`, or `--help`** → show `nlm-clinical-tables-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/cmd/nlm-clinical-tables-pp-mcp@latest
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add nlm-clinical-tables-pp-mcp -- nlm-clinical-tables-pp-mcp
   ```
3. Verify: `claude mcp list`

For a remote host, `nlm-clinical-tables-pp-mcp --transport http` requires `NLM_CLINICAL_TABLES_MCP_HTTP_TOKEN` set to at least 32 characters (callers send `Authorization: Bearer <token>`; `openssl rand -hex 32` prints 64 hex characters and meets that minimum), binds `127.0.0.1:7777` by default, and needs `--tls-cert`/`--tls-key` for any non-loopback `--addr`. Requests with no `Origin` header are accepted. Loopback origins are accepted; any other `Origin` is refused unless listed in `NLM_CLINICAL_TABLES_MCP_HTTP_ALLOWED_ORIGINS` (comma-separated `scheme://host[:port]` values). `NLM_CLINICAL_TABLES_MCP_READ_ONLY=1` drops mirrored write commands (local-write commands that only touch the CLI's own learn store stay) and makes the raw execute tool refuse state-changing calls.

## Direct Use

1. Check if installed: `which nlm-clinical-tables-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   nlm-clinical-tables-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `nlm-clinical-tables-pp-cli <command> --help`.
