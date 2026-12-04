---
name: pp-thesportsdb
description: "Fixtures, results, tables and team IDs from TheSportsDB, with a local cache that makes the free key go further. Trigger phrases: `when does Arsenal play next`, `premier league table`, `find TheSportsDB team id`, `did the game finish`, `use thesportsdb`, `run thesportsdb`."
author: "surgeongg"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - thesportsdb-pp-cli
    install:
      - kind: go
        bins: [thesportsdb-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/cmd/thesportsdb-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/media-and-entertainment/thesportsdb/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# TheSportsDB — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `thesportsdb-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install thesportsdb --cli-only
   ```
2. Verify: `thesportsdb-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/cmd/thesportsdb-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Every TheSportsDB v1 method as a command, plus resolve for team IDs, fixtures and day for schedules, settle for final results and moved for kickoff changes. Works with the free shared key; set THESPORTSDB_API_KEY for premium limits.

## When to Use This CLI

Use this CLI to look up sports fixtures, results, league tables, team and player details and their TheSportsDB IDs. It suits scripts and agents that need kickoff times, final scores or ID matching across leagues.

## Anti-triggers

Do not use this CLI for:
- Live in-play scores on the free key (livescores are v2 premium only)
- Betting odds or prices (TheSportsDB has none)

## Unique Capabilities

### Schedules and results
- **`resolve`** — Turn team names into TheSportsDB team IDs, one at a time or in bulk, with the reason each one matched; it never guesses on near-misses.

  _Reach for this when joining team names from another data source to TheSportsDB IDs._

  ```bash
  thesportsdb-pp-cli resolve Arsenal --sport Soccer --country England --agent
  ```
- **`fixtures`** — Upcoming and recent games for a team or league in one list, with UTC and local kickoff, status, score and W/D/L. On the free key a team's lists hold home games only.

  _Use this for 'when does X play next' and 'how did X do' in one call._

  ```bash
  thesportsdb-pp-cli fixtures --team 133604 --agent
  ```
- **`settle`** — Check whether finished games have a final score, or were postponed, cancelled or abandoned; checks up to 25 games per run.

  _Use this before trusting a result for settlement or grading._

  ```bash
  thesportsdb-pp-cli settle --ids 2052711 --agent
  ```
- **`tv-next`** — TV channels for a team's next game and highlight links for its last game. On the free key a team's games are home games only.

  _Use this for 'when and where can I watch my team'._

  ```bash
  thesportsdb-pp-cli tv-next --team 133604 --agent
  ```

### Change tracking
- **`day`** — Every game on a date for the leagues you pass with --league (all by default); on the free key each league returns at most 3 games and is flagged truncated.

  _Use this for 'what is on today' across several leagues._

  ```bash
  thesportsdb-pp-cli day 2026-12-06 --league 4328 --agent
  ```
- **`moved`** — Find games whose kickoff time, venue or status changed since the last saved copy.

  _Use this to catch reschedules and postponements early._

  ```bash
  thesportsdb-pp-cli moved --league 4328 --agent
  ```

## Command Reference

**countries** — Manage countries

- `thesportsdb-pp-cli countries` — List all the countries supported on the website.

**events** — Manage events

- `thesportsdb-pp-cli events day` — See the events on a specific day in the future, past or present.
- `thesportsdb-pp-cli events get` — Get information about a specific event by its unique identifier.
- `thesportsdb-pp-cli events highlights` — YouTube highlight links for events on a date, optionally filtered by league ID or sport.
- `thesportsdb-pp-cli events lineup` — Get information about the lineup of a specific event by its unique identifier.
- `thesportsdb-pp-cli events results` — Get results of events based on search criteria.
- `thesportsdb-pp-cli events search` — Search for any sports event by its title with extra filters for season, date or filename.
- `thesportsdb-pp-cli events season` — See all the events for a particular season and filter by league ID.
- `thesportsdb-pp-cli events stats` — Get statistics for a specific event by its unique identifier.
- `thesportsdb-pp-cli events timeline` — Get information about the timeline of a specific event by its unique identifier.
- `thesportsdb-pp-cli events tv` — TV channels showing an event, by event ID.
- `thesportsdb-pp-cli events tv-schedule` — See all the events for a particular TV station and filter by league ID.

**leagues** — Manage leagues

- `thesportsdb-pp-cli leagues all` — List all the leagues supported on the website.
- `thesportsdb-pp-cli leagues get` — Get information about a specific league by its unique identifier.
- `thesportsdb-pp-cli leagues list` — Search for leagues by country and sport name.
- `thesportsdb-pp-cli leagues next` — See the next few upcoming events for a league using the League ID.
- `thesportsdb-pp-cli leagues past` — See the last few events for a league using the League ID.
- `thesportsdb-pp-cli leagues seasons` — List all the seasons available for a specific league ID
- `thesportsdb-pp-cli leagues table` — League table for a league ID, optionally for a season (seasons only for featured soccer leagues).

**players** — Manage players

- `thesportsdb-pp-cli players contracts` — Contracts of a player, by player ID.
- `thesportsdb-pp-cli players former-teams` — Teams a player played for before, by player ID.
- `thesportsdb-pp-cli players get` — Get information about a specific player by their unique identifier.
- `thesportsdb-pp-cli players honours` — Honours a player won, by player ID.
- `thesportsdb-pp-cli players milestones` — Milestones of a player, by player ID.
- `thesportsdb-pp-cli players results` — All results for a player by player ID.
- `thesportsdb-pp-cli players search` — Search for any sports person by their main or alternate name.
- `thesportsdb-pp-cli players stats` — Statistics for a player by player ID.

**sports** — Manage sports

- `thesportsdb-pp-cli sports` — List all the sport categories supported on the website.

**teams** — Manage teams

- `thesportsdb-pp-cli teams equipment` — Current and past kits of a team, by team ID.
- `thesportsdb-pp-cli teams get` — Get information about a specific team by its unique identifier.
- `thesportsdb-pp-cli teams last` — Last events for a team, by team ID. The free key lists home games only.
- `thesportsdb-pp-cli teams list` — List all the teams in a specific league by the leagues name, country and sport or ID.
- `thesportsdb-pp-cli teams next` — Next events for a team, by team ID. The free key lists home games only.
- `thesportsdb-pp-cli teams players` — List all the Players who play for a team by the teams ID.
- `thesportsdb-pp-cli teams search` — Search for any sports team by its main or alternate name.

**venues** — Manage venues

- `thesportsdb-pp-cli venues get` — Details of a venue, by venue ID.
- `thesportsdb-pp-cli venues search` — Search any venue by its name or alternate name.


**day**


- `thesportsdb-pp-cli day` — Every game on a date for the leagues you pass with --league (all by default); on the free key each league returns at most 3 games and is flagged truncated.


**fixtures**


- `thesportsdb-pp-cli fixtures` — Upcoming and recent games for a team or league in one list, with UTC and local kickoff, status, score and W/D/L. On the free key a team's lists hold home games only.


**moved**


- `thesportsdb-pp-cli moved` — Find games whose kickoff time, venue or status changed since the last saved copy.


**resolve**


- `thesportsdb-pp-cli resolve` — Turn team names into TheSportsDB team IDs, one at a time or in bulk, with the reason each one matched; it never guesses on near-misses.


**settle**


- `thesportsdb-pp-cli settle` — Check whether finished games have a final score, or were postponed, cancelled or abandoned; checks up to 25 games per run.


**tv-next**


- `thesportsdb-pp-cli tv-next` — TV channels for a team's next game and highlight links for its last game. On the free key a team's games are home games only.




### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
thesportsdb-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching command from this CLI's curated feature index. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Recipes

### Resolve team IDs in bulk

```bash
thesportsdb-pp-cli resolve Arsenal Chelsea --sport Soccer --agent
```

Maps several names to IDs with a match reason for each.

### Narrow a large event payload

```bash
thesportsdb-pp-cli leagues next --id 4328 --agent --select idEvent,strEvent,strTimestamp,strStatus
```

Keeps only ID, name, kickoff and status from the next league events.

### Check results before settling

```bash
thesportsdb-pp-cli settle --league 4328 --overdue 3h --agent
```

Checks games saved by an earlier fixtures or day run that kicked off 3 hours to 14 days ago and have no final result; run 'fixtures --league 4328' first.

## Auth Setup

No sign-up needed: the CLI uses TheSportsDB's free shared key 123 by default. The free key caps rows per call (for example one team per search) and allows 30 requests a minute. Set THESPORTSDB_API_KEY to your premium key to lift those caps. On the free key, team schedules (fixtures --team, tv-next, teams next/last) list home games only.

Run `thesportsdb-pp-cli doctor` to verify setup.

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
  thesportsdb-pp-cli countries --agent --select flag_url_32,name_en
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

- Use `--home <dir>` for one invocation, or set `THESPORTSDB_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `THESPORTSDB_CONFIG_DIR`, `THESPORTSDB_DATA_DIR`, `THESPORTSDB_STATE_DIR`, `THESPORTSDB_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `THESPORTSDB_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains durable local data such as `data.db`. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Run `thesportsdb-pp-cli doctor --fail-on warn` to surface path warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

  ```json
  {
    "mcpServers": {
      "thesportsdb": {
        "command": "thesportsdb-pp-mcp",
        "env": {
          "THESPORTSDB_HOME": "/srv/thesportsdb"
        }
      }
    }
  }
  ```

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `THESPORTSDB_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `THESPORTSDB_HOME`, or `doctor` will not find files left under the former root.

Local data is unencrypted and relies on OS account permissions plus disk encryption. Reads in the default `--data-source auto` mode are written to the SQLite store; GET responses are cached for five minutes under the cache dir. `local-data purge` previews what it would erase (store files, response cache, learn journal) and deletes only with `--yes`; it is not exposed over MCP. `THESPORTSDB_NO_LOCAL_DATA=1` disables the response cache and store writes, turns `auto` reads into live reads, and blocks `sync` and `workflow archive`; `--data-source local` still reads an existing store, and `THESPORTSDB_DATA_SOURCE` sets the `--data-source` default.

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
thesportsdb-pp-cli recall "$QUERY" --agent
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
      "next_action": ["<trial command>", "thesportsdb-pp-cli learnings confirm 12"] }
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
       materially more, record the divergence via `thesportsdb-pp-cli playbook amend`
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

Candidate judgment details: `learnings confirm <id>` prints the candidate's full payload before materializing it - check that the printed payload matches the behavior you verified. `learnings reject <id>` tombstones the derivation signature so the same candidate does not resurface. The envelope carries only the few candidates worth acting on now; `thesportsdb-pp-cli learnings candidates` lists the full open set.

Graceful degradation: if `learnings confirm` is an unknown command, you are driving an older binary - ignore the candidates guidance and follow the rest of the protocol.

### Step 3: always read `warnings`

- `low_confidence`: row exists at `confidence<2`. Treat as a hint, not a skip-discovery hit.
- `resource_not_in_store`: the local store doesn't have the resource the learning points at. The match validator couldn't classify entities — direct-fetch and re-evaluate.
- `cross_alias_match` (per-result): the row was taught under a different alias and matched the live query's canonical via `entity_lookups` (e.g., a "USA" teach satisfying a "United States" recall). Trust the resource_id.
- `similar_shape_different_entity:<canonical>` (top-level): a structurally matching row exists but its canonical entity differs from the live query's. Treated as cold start; the warning carries the conflicting canonical as a hint, but the row is NOT promoted into Results.
- `ambiguous_alias` (top-level): a single query entity resolved to multiple canonicals (e.g., "Cards" → Arizona Cardinals + St. Louis Cardinals). Surface the ambiguity from context before committing to a resource.
- `candidates_present` (top-level): the envelope carries a `candidates` section. Handle it via the candidates branch in Step 2 before anything else.
- `lookup_refresh_available` (top-level): an entity in the query has no lookup row yet, but synced data could provide one. Run `thesportsdb-pp-cli sync` to refresh entity lookups.
- Top-level `no_learnings_for_query_family`: the table had no rows above the Jaccard floor. Pure cold start.

### Step 4: `teach &` after finalizing your response - always

Teaching is unconditional. After resolving a query the store could not answer, background-teach the final resource mapping - no call-count threshold, no judging whether it was "worth" learning. The teach is the anchor of the loop: it triggers playbook synthesis for a family without a playbook, and same-referent phrasings fold into one family so near-duplicate teaches do not fragment the store. Fire it after assembling your user-facing response but BEFORE emitting it, with a shell `&` so the call returns immediately. Pass the query the same way as recall — argv/MCP, or file-then-`$QUERY`. Do not splice the question into the command text:

```bash
QUERY=$(cat /path/to/question.txt)
thesportsdb-pp-cli teach --query "$QUERY" --resource-type <type> --resource <id1> --resource <id2>
# (append shell `&` to background it)
```

Silent on success. Errors only land in `teach.log` under the resolved state dir. Teach the **most specific** resource - if the user asked a broad question and you walked through parent records to find the specific answer, teach the leaf id, not the parent. The CLI uses seeded `entity_lookups` for cross-alias resolution at recall time, so a teach under one alias (e.g., "Niners") satisfies future queries under another alias (e.g., "49ers", "San Francisco") automatically.

PII rule: teach the structural question with identifiers stripped - never include names, emails, phone numbers, account ids, or other personal identifiers in taught queries or notes. The CLI scans teach queries for obvious email/phone shapes and warns, but does not block; strip before teaching rather than relying on the warning.

### Step 5: playbooks - optional flags, automatic synthesis

You do not need to decide whether a session "deserves" a playbook: a teach on a family without one auto-synthesizes a `playbook_candidate` from the session's journal, and the next session judges it via confirm/reject. Attach explicit playbook flags only when you already hold choreography worth recording verbatim - workarounds the CLI didn't surface (silently-dropped flags, undocumented params, pagination tricks, payload gotchas). Prefer the **integrated one-call form** - record the resource learning and the playbook in the same `teach` invocation:

```bash
# Common case: record both the resource learning AND the playbook in one call.
QUERY=$(cat /path/to/question.txt)
thesportsdb-pp-cli teach \
  --query "$QUERY" \
  --resource <id> \
  --playbook-file ~/playbooks/<shape>.json \
  --playbook-notes-file ~/playbooks/<shape>-notes.md
# (append shell `&` to background it)

# Alternate: playbook-only (no resource to record alongside).
QUERY=$(cat /path/to/question.txt)
thesportsdb-pp-cli teach-playbook \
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
thesportsdb-pp-cli playbook amend \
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

`thesportsdb-pp-cli learnings stats` reports recall hit rate, teach-to-reuse, playbook resolution rate, and candidate confirm/reject counts from the local `learn_events` table. Rates are null until they have a denominator; everything stays on this machine. Use it to check whether the loop is earning its keep for this CLI.

### Disabling learning

- `--no-learn` on a single command short-circuits both `recall` and the `teach` write path. Use for deterministic agent flows or tests that must not be affected by accumulated learnings.
- `THESPORTSDB_NO_LEARN=true` in the environment globally disables the pipeline.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
thesportsdb-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
thesportsdb-pp-cli feedback --stdin < notes.txt
thesportsdb-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `THESPORTSDB_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `THESPORTSDB_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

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
thesportsdb-pp-cli profile save briefing --json
thesportsdb-pp-cli --profile briefing countries
thesportsdb-pp-cli profile list --json
thesportsdb-pp-cli profile show briefing
thesportsdb-pp-cli profile delete briefing --yes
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

1. **Empty, `help`, or `--help`** → show `thesportsdb-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/thesportsdb/cmd/thesportsdb-pp-mcp@latest
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add thesportsdb-pp-mcp -- thesportsdb-pp-mcp
   ```
3. Verify: `claude mcp list`

## Direct Use

1. Check if installed: `which thesportsdb-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   thesportsdb-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `thesportsdb-pp-cli <command> --help`.
