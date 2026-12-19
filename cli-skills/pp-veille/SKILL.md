---
name: pp-veille
description: "Email, domain, phone, IP, VAT and IBAN checks from the terminal, plus sign-up verdicts, list cleaning, supplier KYB and drift re-checks that never pay twice for the same answer. Trigger phrases: `is this email disposable`, `validate this VAT number`, `check this IBAN`, `is this IP a VPN`, `clean this email list`, `use veille`, `run veille`."
author: "Josselin"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - veille-pp-cli
    install:
      - kind: go
        bins: [veille-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/developer-tools/veille/cmd/veille-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/developer-tools/veille/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# Veille — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `veille-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install veille --cli-only
   ```
2. Verify: `veille-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/veille/cmd/veille-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Every Veille endpoint as a typed command, from email and SMTP qualification to IP reputation, VIES VAT and IBAN validation, and ECB rates. On top: signup fuses email, IP and phone into one allow/review/block verdict, clean and kyb process whole files with a credit cap, recheck reports what changed since the last check, and preflight, spend and asn keep credits and abuse networks in view.

## When to Use This CLI

Use this CLI when an agent needs to know whether an email, domain, phone number or IP address looks real or risky, whether an EU VAT number or IBAN is valid and who it belongs to, or what an amount is worth at today's ECB rate. It also fits list work: cleaning a mailing list by verdict, checking a supplier file, re-checking stored values for changes, and keeping credit spend in view.

## Anti-triggers

Do not use this CLI for:
- Sending email or testing inbox placement of a campaign
- Non-EU tax identifiers such as US EINs or UK UTRs
- Payment initiation or checking that a bank account has funds
- Geolocating a user precisely or identifying a person behind an IP

## Unique Capabilities

### Decisions, not documents
- **`signup`** — One allow, review or block verdict for a sign-up from its email, IP and optional phone, with the reasons that drove it.

  _Reach for it when an agent must decide whether a new account looks real without reasoning over three JSON documents._

  ```bash
  veille-pp-cli signup --email jane.doe@example.com --ip 8.8.8.8 --agent
  ```

### Lists at scale
- **`clean`** — Split an email list into valid, risky, invalid, disposable and unknown files, de-duplicated by normalized email, with a credit cap.

  _The default way to clean a mailing list before a campaign without paying twice for the same address._

  ```bash
  veille-pp-cli clean leads.csv --column email --out-dir clean --max-credits 500
  ```
- **`kyb`** — Check the VAT number and IBAN of every supplier in a file and flag country mismatches, non-SEPA IBANs and names that differ from the VIES record.

  _Use it for supplier onboarding or before an invoice run instead of checking VIES and IBAN sites one by one._

  ```bash
  veille-pp-cli kyb vendors.csv --vat-column vat --iban-column iban --name-column supplier --json
  ```

### Change over time
- **`recheck`** — Re-verify stored values of one kind and report what changed: a VAT number that went invalid, a renamed company, a domain that turned disposable, a risk score that jumped.

  _Answers 'which of my suppliers or customers changed since last month' in one call._

  ```bash
  veille-pp-cli recheck --kind vat --older-than 30d --dry-run
  ```
- **`asn`** — Roll up checked IPs by network (ASN) with VPN, proxy, Tor, datacenter and abuser counts and threat scores, or print a blocklist.

  _Turns a week of IP checks into the networks worth rate-limiting, without a spreadsheet._

  ```bash
  veille-pp-cli asn --since 7d --json
  ```

### Credits under control
- **`spend`** — Credits spent by this CLI per endpoint or day, credits saved by reuse, and the date the balance runs out at the current pace.

  _Tells an agent whether the account can afford more checks this cycle._

  ```bash
  veille-pp-cli spend --since 30d --by endpoint --json
  ```
- **`preflight`** — Price a planned list after de-duplication and reuse of stored answers, then check it against remaining credits, key quotas and, when the plan includes stats, engine health, before spending anything.

  _Run it before clean, kyb or batch on a large file to see whether the run fits the balance and the key's quotas._

  ```bash
  veille-pp-cli preflight emailq leads.csv --column email --json
  ```

## Command Reference

**intelligence** — email, phone, IP and domain checks (add `--is-async` for a job id, then `wait <job-id>`)

- `veille-pp-cli intelligence domain` — Check any domain. Detects disposable email providers, public webmail, relay services, and education domains.
- `veille-pp-cli intelligence email` — Validate any email address in a single call.
- `veille-pp-cli intelligence emailq` — Deep email deliverability verification.
- `veille-pp-cli intelligence ip` — Assess the reputation of any IP address.
- `veille-pp-cli intelligence phone` — Validate any phone number in E.164 format.

**stats** — engine health (free; a plan feature: HTTP 403 means it is not enabled on the account)

- `veille-pp-cli stats` — Infrastructure health for an engine or endpoint over the last hour. Not scoped to your account or tenant.

**usage** — balance, quotas and rate limit (free; read `remaining` and `subscription`, not `credits`, which only counts one-time packs)

- `veille-pp-cli usage` — Retrieve real-time usage statistics and credit balance for your Veille account.

**vat** — VIES VAT numbers, IBANs and ECB rates (`vat check` is an alias of `vat vat`)

- `veille-pp-cli vat iban` — Validate any IBAN and retrieve associated bank details.
- `veille-pp-cli vat rates` — Get current ECB exchange rates for any supported base currency. Optionally filter to specific target currencies.
- `veille-pp-cli vat vat` — Validate a European VAT number against the VIES database.

**veille-jobs** — async job status (free); `wait <job-id>` polls until the job finishes

- `veille-pp-cli veille-jobs <id>` — Poll the status, progress (0–100) and result of a job started with `is_async=true`. Polling is free.


**asn**


- `veille-pp-cli asn` — Roll up checked IPs by network (ASN) with VPN, proxy, Tor, datacenter and abuser counts and threat scores, or print a blocklist.


**clean**


- `veille-pp-cli clean` — Split an email list into valid, risky, invalid, disposable and unknown files, de-duplicated by normalized email, with a credit cap.


**kyb**


- `veille-pp-cli kyb` — Check the VAT number and IBAN of every supplier in a file and flag country mismatches, non-SEPA IBANs and names that differ from the VIES record.


**preflight**


- `veille-pp-cli preflight` — Price a planned list after de-duplication and reuse of stored answers, then check it against remaining credits, key quotas and, when the plan includes stats, engine health, before spending anything.


**recheck**


- `veille-pp-cli recheck` — Re-verify stored values of one kind and report what changed: a VAT number that went invalid, a renamed company, a domain that turned disposable, a risk score that jumped.


**signup**


- `veille-pp-cli signup` — One allow, review or block verdict for a sign-up from its email, IP and optional phone, with the reasons that drove it.


**spend**


- `veille-pp-cli spend` — Credits spent by this CLI per endpoint or day, credits saved by reuse, and the date the balance runs out at the current pace.


**batch**


- `veille-pp-cli batch <kind> [value...]` — Run one check kind over values, files (`--file`, CSV via `--column`) or stdin, with de-duplication, reuse of stored answers, `--max-credits` and resumable `--out results.jsonl`.


**wait**


- `veille-pp-cli wait <job-id>` — Poll a job started with `--is-async` until it finishes (free); `--wait-timeout` bounds the wait.


**request**


- `veille-pp-cli request <path>` — Call any `/v1/` path with `--param name=value`, `--params` JSON or `--params-file`; use typed commands when they cover the call.




### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
veille-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching runnable command. Curated features and promoted commands keep their descriptions as ranking boosts, and an exact command path or name outranks a fuzzy match. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Recipes

### Decide on a suspicious sign-up

```bash
veille-pp-cli signup --email jane.doe@example.com --ip 8.8.8.8 --phone +33612345678 --json
```

One verdict with reasons from three checks; stored answers younger than a day are reused.

### Narrow an email check to what matters

```bash
veille-pp-cli intelligence email --query jane.doe@example.com --agent --select risk_score,disposable,role_account,dns.mx
```

The email answer carries DNS records and many flags; --select keeps the context small.

### Clean a lead list before a campaign

```bash
veille-pp-cli clean leads.csv --column email --out-dir clean --max-credits 500
```

Writes one CSV per verdict that has rows; refuses to start if the estimate is above 500 credits and stops before spend passes it.

### Supplier check before an invoice run

```bash
veille-pp-cli kyb vendors.csv --vat-column vat --iban-column iban --name-column supplier --csv
```

One row per supplier with VIES company, bank, BIC and mismatch flags.

### What changed since last month

```bash
veille-pp-cli recheck --kind vat --older-than 30d --dry-run
```

Lists the stored VAT checks due for a re-check and what it would cost; drop --dry-run to run it.

## Auth Setup
Run `veille-pp-cli auth setup` to print the URL and steps for getting a key (add `--launch` to open the URL). Then set:

```bash
export VEILLE_API_KEY="<your-key>"
```
To persist credentials, use `echo "$TOKEN" | veille-pp-cli auth set-token`. Stored secrets live in `credentials.toml` under the data dir, not in `config.toml`.

Run `veille-pp-cli doctor` to verify setup.

## Agent Mode

Add `--agent` to any command. Expands to: `--json --compact --no-input --no-color`.

Global format flags share one contract on promoted, novel, and `--deliver` paths:

- `--json` — one JSON document on stdout (progress and warnings go to stderr). Hand-written commands (signup, clean, kyb, batch, recheck, spend, preflight, asn) print their report as bare JSON with `--json`; `--agent` wraps it in the envelope
- `--compact` — keep identity/status/timestamp fields; does not change the document vs stream shape
- `--csv` / `--plain` — tabular rows (collection envelopes unwrap to the row array). `--csv` prefixes `'` on a cell or header key that starts with `=`, `+`, `-`, `@`, tab, CR, or LF (fullwidth `＝＋－＠` too) so a spreadsheet does not run it as a formula; a plain signed number such as `-5` or `+2.5e3` is unchanged.
- `--quiet` — one identity value per row, no envelope

- **Pipeable** — JSON on stdout, errors on stderr
- **Filterable** — `--select` keeps a subset of fields. Dotted paths descend into nested structures; arrays traverse element-wise. Critical for keeping context small on verbose APIs:

  ```bash
  veille-pp-cli intelligence domain --query tempmail.org --agent --select disposable,dns,domain
  ```
- **Previewable** — `--dry-run` shows the request without sending. A completed dry run exits 0 with `"success": true` and `"dry_run": true` and no HTTP `status`; validation failures still exit non-zero with `"success": false`.
- **Offline-friendly** — `spend`, `asn`, `recheck --dry-run` and the reuse estimate in `preflight` read the local SQLite history without calling the API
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

- Use `--home <dir>` for one invocation, or set `VEILLE_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `VEILLE_CONFIG_DIR`, `VEILLE_DATA_DIR`, `VEILLE_STATE_DIR`, `VEILLE_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `VEILLE_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains `credentials.toml`, `data.db`, and auth sidecars. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Stored secrets live in `credentials.toml` under the data dir. Existing legacy `config.toml` secrets are read for compatibility and leave `config.toml` on the first auth write.
- Run `veille-pp-cli doctor --fail-on warn` to surface path and credential-location warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

  ```json
  {
    "mcpServers": {
      "veille": {
        "command": "veille-pp-mcp",
        "env": {
          "VEILLE_HOME": "/srv/veille"
        }
      }
    }
  }
  ```

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `VEILLE_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `VEILLE_HOME`, or `doctor` will not find credentials left under the former root.

Local data is unencrypted and relies on OS account permissions plus disk encryption. Reads in the default `--data-source auto` mode are written to the SQLite store; GET responses are cached for five minutes under the cache dir. `local-data purge` previews what it would erase (store files, response cache, learn journal) and deletes only with `--yes`; it is not exposed over MCP. `VEILLE_NO_LOCAL_DATA=1` disables the response cache and store writes, and turns `auto` reads into live reads; `--data-source local` still reads an existing store, and `VEILLE_DATA_SOURCE` sets the `--data-source` default.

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
veille-pp-cli recall "$QUERY" --agent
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
      "next_action": ["<trial command>", "veille-pp-cli learnings confirm 12"] }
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
       materially more, record the divergence via `veille-pp-cli playbook amend`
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

Candidate judgment details: `learnings confirm <id>` prints the candidate's full payload before materializing it - check that the printed payload matches the behavior you verified. `learnings reject <id>` tombstones the derivation signature so the same candidate does not resurface. The envelope carries only the few candidates worth acting on now; `veille-pp-cli learnings candidates` lists the full open set.

Graceful degradation: if `learnings confirm` is an unknown command, you are driving an older binary - ignore the candidates guidance and follow the rest of the protocol.

### Step 3: always read `warnings`

- `low_confidence`: row exists at `confidence<2`. Treat as a hint, not a skip-discovery hit.
- `resource_not_in_store`: the local store doesn't have the resource the learning points at. The match validator couldn't classify entities — direct-fetch and re-evaluate.
- `cross_alias_match` (per-result): the row was taught under a different alias and matched the live query's canonical via `entity_lookups` (e.g., a "USA" teach satisfying a "United States" recall). Trust the resource_id.
- `similar_shape_different_entity:<canonical>` (top-level): a structurally matching row exists but its canonical entity differs from the live query's. Treated as cold start; the warning carries the conflicting canonical as a hint, but the row is NOT promoted into Results.
- `ambiguous_alias` (top-level): a single query entity resolved to multiple canonicals (e.g., "Cards" → Arizona Cardinals + St. Louis Cardinals). Surface the ambiguity from context before committing to a resource.
- `candidates_present` (top-level): the envelope carries a `candidates` section. Handle it via the candidates branch in Step 2 before anything else.
- Top-level `no_learnings_for_query_family`: the table had no rows above the Jaccard floor. Pure cold start.

### Step 4: `teach &` after finalizing your response - always

Teaching is unconditional. After resolving a query the store could not answer, background-teach the final resource mapping - no call-count threshold, no judging whether it was "worth" learning. The teach is the anchor of the loop: it triggers playbook synthesis for a family without a playbook, and same-referent phrasings fold into one family so near-duplicate teaches do not fragment the store. Fire it after assembling your user-facing response but BEFORE emitting it, with a shell `&` so the call returns immediately. Pass the query the same way as recall — argv/MCP, or file-then-`$QUERY`. Do not splice the question into the command text:

```bash
QUERY=$(cat /path/to/question.txt)
veille-pp-cli teach --query "$QUERY" --resource-type <type> --resource <id1> --resource <id2>
# (append shell `&` to background it)
```

Silent on success. Errors only land in `teach.log` under the resolved state dir. Teach the **most specific** resource - if the user asked a broad question and you walked through parent records to find the specific answer, teach the leaf id, not the parent. The CLI uses seeded `entity_lookups` for cross-alias resolution at recall time, so a teach under one alias (e.g., "Niners") satisfies future queries under another alias (e.g., "49ers", "San Francisco") automatically.

PII rule: teach the structural question with identifiers stripped - never include names, emails, phone numbers, account ids, or other personal identifiers in taught queries or notes. The CLI scans teach queries for obvious email/phone shapes and warns, but does not block; strip before teaching rather than relying on the warning.

### Step 5: playbooks - optional flags, automatic synthesis

You do not need to decide whether a session "deserves" a playbook: a teach on a family without one auto-synthesizes a `playbook_candidate` from the session's journal, and the next session judges it via confirm/reject. Attach explicit playbook flags only when you already hold choreography worth recording verbatim - workarounds the CLI didn't surface (silently-dropped flags, undocumented params, pagination tricks, payload gotchas). Prefer the **integrated one-call form** - record the resource learning and the playbook in the same `teach` invocation:

```bash
# Common case: record both the resource learning AND the playbook in one call.
QUERY=$(cat /path/to/question.txt)
veille-pp-cli teach \
  --query "$QUERY" \
  --resource <id> \
  --playbook-file ~/playbooks/<shape>.json \
  --playbook-notes-file ~/playbooks/<shape>-notes.md
# (append shell `&` to background it)

# Alternate: playbook-only (no resource to record alongside).
QUERY=$(cat /path/to/question.txt)
veille-pp-cli teach-playbook \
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
veille-pp-cli playbook amend \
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

`veille-pp-cli learnings stats` reports recall hit rate, teach-to-reuse, playbook resolution rate, and candidate confirm/reject counts from the local `learn_events` table. Rates are null until they have a denominator; everything stays on this machine. Use it to check whether the loop is earning its keep for this CLI.

### Disabling learning

- `--no-learn` on a single command short-circuits both `recall` and the `teach` write path. Use for deterministic agent flows or tests that must not be affected by accumulated learnings.
- `VEILLE_NO_LEARN=true` in the environment globally disables the pipeline.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
veille-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
veille-pp-cli feedback --stdin < notes.txt
veille-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `VEILLE_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `VEILLE_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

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
veille-pp-cli profile save briefing --json
veille-pp-cli --profile briefing intelligence domain --query tempmail.org
veille-pp-cli profile list --json
veille-pp-cli profile show briefing
veille-pp-cli profile delete briefing --yes
```

Explicit flags always win over profile values; profile values win over defaults. `agent-context` lists all available profiles under `available_profiles` so introspecting agents discover them at runtime.

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 2 | Usage error (wrong arguments) |
| 3 | Resource not found |
| 4 | Authentication required |
| 5 | API error (upstream issue) |
| 7 | Rate limited (wait and retry) |
| 10 | Config error |

## Argument Parsing

Parse `$ARGUMENTS`:

1. **Empty, `help`, or `--help`** → show `veille-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/developer-tools/veille/cmd/veille-pp-mcp@latest
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add veille-pp-mcp -- veille-pp-mcp
   ```
3. Verify: `claude mcp list`

For a remote host, `veille-pp-mcp --transport http` requires `VEILLE_MCP_HTTP_TOKEN` set to at least 32 characters (callers send `Authorization: Bearer <token>`; `openssl rand -hex 32` prints 64 hex characters and meets that minimum), binds `127.0.0.1:7777` by default, and needs `--tls-cert`/`--tls-key` for any non-loopback `--addr`. Requests with no `Origin` header are accepted. Loopback origins are accepted; any other `Origin` is refused unless listed in `VEILLE_MCP_HTTP_ALLOWED_ORIGINS` (comma-separated `scheme://host[:port]` values). `VEILLE_MCP_READ_ONLY=1` drops mirrored write commands (local-write commands that only touch the CLI's own learn store stay) and makes the raw execute tool refuse state-changing calls.

## Direct Use

1. Check if installed: `which veille-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   veille-pp-cli vat vat --query IE6388047V --agent
   ```
4. If ambiguous, drill into subcommand help, for example `veille-pp-cli intelligence --help`.
