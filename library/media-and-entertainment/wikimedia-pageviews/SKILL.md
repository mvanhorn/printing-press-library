---
name: pp-wikimedia-pageviews
description: "Wikipedia traffic answers with correct zero handling: summaries, spikes, trending movers, and project health in one command. Trigger phrases: `how many pageviews did`, `wikipedia traffic for`, `what's trending on wikipedia`, `top wikipedia articles`, `use wikimedia-pageviews`, `run wikimedia-pageviews`."
author: "Matt Van Horn"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - wikimedia-pageviews-pp-cli
    install:
      - kind: go
        bins: [wikimedia-pageviews-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/media-and-entertainment/wikimedia-pageviews/cmd/wikimedia-pageviews-pp-cli
---

# Wikimedia Pageviews — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `wikimedia-pageviews-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install wikimedia-pageviews --cli-only
   ```
2. Verify: `wikimedia-pageviews-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/wikimedia-pageviews/cmd/wikimedia-pageviews-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Covers every Wikimedia Analytics (AQS) metrics endpoint with typed flags, plus summary, compare, spikes, trending, breakdown, and health-report commands that fill missing days with zero and send requests one at a time so the API does not throttle you. No key needed.

## When to Use This CLI

Use this CLI when an agent or analyst needs Wikipedia or sister-project traffic and contribution metrics: article pageviews, top articles, country data, unique devices, editors, edits, or Commons media requests.

## Anti-triggers

Do not use this CLI for:
- Reading or searching article content; use the wikipedia CLI instead.
- Editing Wikipedia or any write action.
- Real-time (sub-hourly) traffic; AQS data lands hours after the fact.

## Unique Capabilities

### Answers, not raw series
- **`summary`** — Total, daily average, median, peak day, and change vs the previous window for one article, with missing days counted as zero.

  _Answer 'how popular is X on Wikipedia' with correct numbers in one call._

  ```bash
  wikimedia-pageviews-pp-cli summary Albert_Einstein --days 30 --agent
  ```
- **`trending`** — Biggest risers, new entrants, and drop-outs in a project's top list versus the previous day, with Main_Page and Special: noise removed.

  _Use it to find what people are suddenly reading about._

  ```bash
  wikimedia-pageviews-pp-cli trending --project en.wikipedia --date 2026-12-02 --agent
  ```
- **`health-report`** — Monthly pageviews, unique devices, active editors, edits, and new users for a project in one table with month-over-month change.

  _One call for a project's traffic and community health._

  ```bash
  wikimedia-pageviews-pp-cli health-report --project de.wikipedia --months 6 --agent
  ```
- **`spikes`** — Days where an article's views jumped well above its trailing median, with the multiplier.

  _Use it to date when attention to a topic jumped._

  ```bash
  wikimedia-pageviews-pp-cli spikes Albert_Einstein --days 90 --threshold 3 --agent
  ```
- **`breakdown`** — Desktop vs mobile and human vs automated shares for an article, with a bot-suspect flag.

  _Check whether a traffic spike is real readers or bots._

  ```bash
  wikimedia-pageviews-pp-cli breakdown Albert_Einstein --days 30 --agent
  ```
- **`attention-gap`** — Ranks articles by views per edit to surface popular pages that get little editing.

  _Helps editors pick high-traffic pages that need work._

  ```bash
  wikimedia-pageviews-pp-cli attention-gap Albert_Einstein Marie_Curie --days 90 --agent
  ```

### Local history
- **`top-history`** — Days an article appeared in saved top lists, its best rank, first and last appearance, and current streak.

  _See how long a topic has stayed among the most read articles._

  ```bash
  wikimedia-pageviews-pp-cli top-history Albert_Einstein --project en.wikipedia --fetch-days 7 --agent
  ```

## Command Reference

**bytes-difference** — Bytes added or removed by edits

- `wikimedia-pageviews-pp-cli bytes-difference absolute-aggregate` — Absolute bytes changed over time for a project
- `wikimedia-pageviews-pp-cli bytes-difference absolute-per-page` — Absolute bytes changed over time for one page
- `wikimedia-pageviews-pp-cli bytes-difference net-aggregate` — Net bytes changed over time for a project
- `wikimedia-pageviews-pp-cli bytes-difference net-per-page` — Net bytes changed over time for one page

**edited-pages** — Counts and top lists of edited pages

- `wikimedia-pageviews-pp-cli edited-pages aggregate` — Number of edited pages over time
- `wikimedia-pageviews-pp-cli edited-pages new` — Number of newly created pages over time
- `wikimedia-pageviews-pp-cli edited-pages top-by-absolute-bytes-difference` — Top 100 pages by absolute bytes changed
- `wikimedia-pageviews-pp-cli edited-pages top-by-edits` — Top 100 pages by edit count
- `wikimedia-pageviews-pp-cli edited-pages top-by-net-bytes-difference` — Top 100 pages by net bytes changed

**editors** — Editor counts and top editors

- `wikimedia-pageviews-pp-cli editors aggregate` — Number of editors over time
- `wikimedia-pageviews-pp-cli editors top-by-absolute-bytes-difference` — Top 100 editors by absolute bytes changed
- `wikimedia-pageviews-pp-cli editors top-by-edits` — Top 100 editors by edit count
- `wikimedia-pageviews-pp-cli editors top-by-net-bytes-difference` — Top 100 editors by net bytes changed

**edits** — Edit counts for a project or a page

- `wikimedia-pageviews-pp-cli edits aggregate` — Number of edits over time for a project
- `wikimedia-pageviews-pp-cli edits per-page` — Number of edits over time for one page

**legacy** — Legacy pagecounts (December 2007 to August 2016)

- `wikimedia-pageviews-pp-cli legacy <project>` — Legacy pagecount time series for a project

**mediarequests** — Wikimedia Commons media file request counts

- `wikimedia-pageviews-pp-cli mediarequests aggregate` — Media request time series across all files
- `wikimedia-pageviews-pp-cli mediarequests per-file` — Media request time series for one file
- `wikimedia-pageviews-pp-cli mediarequests top` — Top 1000 most requested media files for a day

**pageviews** — Pageview counts per article, per project, and top lists

- `wikimedia-pageviews-pp-cli pageviews aggregate` — Pageview time series for a whole project (or all-projects)
- `wikimedia-pageviews-pp-cli pageviews per-article` — Pageview time series for one article
- `wikimedia-pageviews-pp-cli pageviews top` — Top 1000 most viewed articles for a day (or a month with --day all-days)
- `wikimedia-pageviews-pp-cli pageviews top-by-country` — Countries ranked by pageviews to a project for a month (views bucketed)
- `wikimedia-pageviews-pp-cli pageviews top-per-country` — Most viewed articles across all projects from one country for a day

**registered-users** — New registered user counts

- `wikimedia-pageviews-pp-cli registered-users <project>` — Number of newly registered users over time

**unique-devices** — Estimated unique devices visiting a project

- `wikimedia-pageviews-pp-cli unique-devices <project>` — Unique devices time series for a project


**attention-gap**


- `wikimedia-pageviews-pp-cli attention-gap` — Ranks articles by views per edit to surface popular pages that get little editing.


**breakdown**


- `wikimedia-pageviews-pp-cli breakdown` — Desktop vs mobile and human vs automated shares for an article, with a bot-suspect flag.


**health-report**


- `wikimedia-pageviews-pp-cli health-report` — Monthly pageviews, unique devices, active editors, edits, and new users for a project in one table with month-over-month change.


**spikes**


- `wikimedia-pageviews-pp-cli spikes` — Days where an article's views jumped well above its trailing median, with the multiplier.


**summary**


- `wikimedia-pageviews-pp-cli summary` — Total, daily average, median, peak day, and change vs the previous window for one article, with missing days counted as zero.


**top-history**


- `wikimedia-pageviews-pp-cli top-history` — Days an article appeared in saved top lists, its best rank, first and last appearance, and current streak.


**trending**


- `wikimedia-pageviews-pp-cli trending` — Biggest risers, new entrants, and drop-outs in a project's top list versus the previous day, with Main_Page and Special: noise removed.




### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
wikimedia-pageviews-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching runnable command. Curated features and promoted commands keep their descriptions as ranking boosts, and an exact command path or name outranks a fuzzy match. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Recipes

### Article stats for the last month

```bash
wikimedia-pageviews-pp-cli summary Albert_Einstein --days 30 --agent
```

Totals, average, peak day, and change vs the prior 30 days.

### Only the top 3 articles from a day

```bash
wikimedia-pageviews-pp-cli pageviews top en.wikipedia --year 2026 --month 11 --day 01 --agent --select items.articles.article,items.articles.views
```

Narrows the large top-1000 payload to titles and views.

### Date a spike

```bash
wikimedia-pageviews-pp-cli spikes Albert_Einstein --days 90 --agent
```

Lists days far above the trailing median.

### Project health over six months

```bash
wikimedia-pageviews-pp-cli health-report --project en.wikipedia --months 6 --agent
```

Views, devices, editors, edits, and new users in one table.

## Auth Setup

No authentication. Every request sends a descriptive User-Agent as Wikimedia requires. Requests are sent one at a time and retried with backoff on 429.

Run `wikimedia-pageviews-pp-cli doctor` to verify setup.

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
  wikimedia-pageviews-pp-cli unique-devices mock-value --access-site all-sites --granularity daily --start 20261101 --end 20261103 --agent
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

- Use `--home <dir>` for one invocation, or set `WIKIMEDIA_PAGEVIEWS_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `WIKIMEDIA_PAGEVIEWS_CONFIG_DIR`, `WIKIMEDIA_PAGEVIEWS_DATA_DIR`, `WIKIMEDIA_PAGEVIEWS_STATE_DIR`, `WIKIMEDIA_PAGEVIEWS_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `WIKIMEDIA_PAGEVIEWS_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains durable local data such as `data.db`. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Run `wikimedia-pageviews-pp-cli doctor --fail-on warn` to surface path warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

  ```json
  {
    "mcpServers": {
      "wikimedia-pageviews": {
        "command": "wikimedia-pageviews-pp-mcp",
        "env": {
          "WIKIMEDIA_PAGEVIEWS_HOME": "/srv/wikimedia-pageviews"
        }
      }
    }
  }
  ```

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `WIKIMEDIA_PAGEVIEWS_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `WIKIMEDIA_PAGEVIEWS_HOME`, or `doctor` will not find files left under the former root.

Local data is unencrypted and relies on OS account permissions plus disk encryption. Reads in the default `--data-source auto` mode are written to the SQLite store; GET responses are cached for five minutes under the cache dir. `local-data purge` previews what it would erase (store files, response cache, learn journal) and deletes only with `--yes`; it is not exposed over MCP. `WIKIMEDIA_PAGEVIEWS_NO_LOCAL_DATA=1` disables the response cache and store writes, turns `auto` reads into live reads, and blocks `sync` and `workflow archive`; `--data-source local` still reads an existing store, and `WIKIMEDIA_PAGEVIEWS_DATA_SOURCE` sets the `--data-source` default.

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
wikimedia-pageviews-pp-cli recall "$QUERY" --agent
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
      "next_action": ["<trial command>", "wikimedia-pageviews-pp-cli learnings confirm 12"] }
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
       materially more, record the divergence via `wikimedia-pageviews-pp-cli playbook amend`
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

Candidate judgment details: `learnings confirm <id>` prints the candidate's full payload before materializing it - check that the printed payload matches the behavior you verified. `learnings reject <id>` tombstones the derivation signature so the same candidate does not resurface. The envelope carries only the few candidates worth acting on now; `wikimedia-pageviews-pp-cli learnings candidates` lists the full open set.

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
wikimedia-pageviews-pp-cli teach --query "$QUERY" --resource-type <type> --resource <id1> --resource <id2>
# (append shell `&` to background it)
```

Silent on success. Errors only land in `teach.log` under the resolved state dir. Teach the **most specific** resource - if the user asked a broad question and you walked through parent records to find the specific answer, teach the leaf id, not the parent. The CLI uses seeded `entity_lookups` for cross-alias resolution at recall time, so a teach under one alias (e.g., "Niners") satisfies future queries under another alias (e.g., "49ers", "San Francisco") automatically.

PII rule: teach the structural question with identifiers stripped - never include names, emails, phone numbers, account ids, or other personal identifiers in taught queries or notes. The CLI scans teach queries for obvious email/phone shapes and warns, but does not block; strip before teaching rather than relying on the warning.

### Step 5: playbooks - optional flags, automatic synthesis

You do not need to decide whether a session "deserves" a playbook: a teach on a family without one auto-synthesizes a `playbook_candidate` from the session's journal, and the next session judges it via confirm/reject. Attach explicit playbook flags only when you already hold choreography worth recording verbatim - workarounds the CLI didn't surface (silently-dropped flags, undocumented params, pagination tricks, payload gotchas). Prefer the **integrated one-call form** - record the resource learning and the playbook in the same `teach` invocation:

```bash
# Common case: record both the resource learning AND the playbook in one call.
QUERY=$(cat /path/to/question.txt)
wikimedia-pageviews-pp-cli teach \
  --query "$QUERY" \
  --resource <id> \
  --playbook-file ~/playbooks/<shape>.json \
  --playbook-notes-file ~/playbooks/<shape>-notes.md
# (append shell `&` to background it)

# Alternate: playbook-only (no resource to record alongside).
QUERY=$(cat /path/to/question.txt)
wikimedia-pageviews-pp-cli teach-playbook \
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
wikimedia-pageviews-pp-cli playbook amend \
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

`wikimedia-pageviews-pp-cli learnings stats` reports recall hit rate, teach-to-reuse, playbook resolution rate, and candidate confirm/reject counts from the local `learn_events` table. Rates are null until they have a denominator; everything stays on this machine. Use it to check whether the loop is earning its keep for this CLI.

### Disabling learning

- `--no-learn` on a single command short-circuits both `recall` and the `teach` write path. Use for deterministic agent flows or tests that must not be affected by accumulated learnings.
- `WIKIMEDIA_PAGEVIEWS_NO_LEARN=true` in the environment globally disables the pipeline.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
wikimedia-pageviews-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
wikimedia-pageviews-pp-cli feedback --stdin < notes.txt
wikimedia-pageviews-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `WIKIMEDIA_PAGEVIEWS_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `WIKIMEDIA_PAGEVIEWS_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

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
wikimedia-pageviews-pp-cli profile save briefing --json
wikimedia-pageviews-pp-cli --profile briefing unique-devices mock-value --access-site all-sites --granularity daily --start 20261101 --end 20261103
wikimedia-pageviews-pp-cli profile list --json
wikimedia-pageviews-pp-cli profile show briefing
wikimedia-pageviews-pp-cli profile delete briefing --yes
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

1. **Empty, `help`, or `--help`** → show `wikimedia-pageviews-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/wikimedia-pageviews/cmd/wikimedia-pageviews-pp-mcp@latest
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add wikimedia-pageviews-pp-mcp -- wikimedia-pageviews-pp-mcp
   ```
3. Verify: `claude mcp list`

For a remote host, `wikimedia-pageviews-pp-mcp --transport http` requires `WIKIMEDIA_PAGEVIEWS_MCP_HTTP_TOKEN` set to at least 32 characters (callers send `Authorization: Bearer <token>`; `openssl rand -hex 32` prints 64 hex characters and meets that minimum), binds `127.0.0.1:7777` by default, and needs `--tls-cert`/`--tls-key` for any non-loopback `--addr`. Requests with no `Origin` header are accepted. Loopback origins are accepted; any other `Origin` is refused unless listed in `WIKIMEDIA_PAGEVIEWS_MCP_HTTP_ALLOWED_ORIGINS` (comma-separated `scheme://host[:port]` values). `WIKIMEDIA_PAGEVIEWS_MCP_READ_ONLY=1` drops mirrored write commands (local-write commands that only touch the CLI's own learn store stay) and makes the raw execute tool refuse state-changing calls.

## Direct Use

1. Check if installed: `which wikimedia-pageviews-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   wikimedia-pageviews-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `wikimedia-pageviews-pp-cli <command> --help`.
