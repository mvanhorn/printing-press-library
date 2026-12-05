---
name: pp-musicbrainz
description: "The open music graph for agents: search, discographies, tracklists, credits and identifier resolution, with the 1 req/s rule built in. Trigger phrases: `discography of an artist`, `tracklist for an album`, `who produced this song`, `look up an ISRC`, `who is in the band`, `use musicbrainz`, `run musicbrainz-pp-cli`."
author: "Matt Van Horn"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - musicbrainz-pp-cli
    install:
      - kind: go
        bins: [musicbrainz-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/media-and-entertainment/musicbrainz/cmd/musicbrainz-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/media-and-entertainment/musicbrainz/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# MusicBrainz — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `musicbrainz-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install musicbrainz --cli-only
   ```
2. Verify: `musicbrainz-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/musicbrainz/cmd/musicbrainz-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Search, lookup and browse endpoints for every core MusicBrainz entity, plus compound commands like discography, tracklist, credits and resolve that answer common music questions in one call. Requests are paced at MusicBrainz's 1 request/second limit (shared across processes on one machine) and carry a descriptive User-Agent, which keeps agents clear of 503 throttling.

## When to Use This CLI

Use this CLI when an agent needs factual music metadata: artist discographies, album tracklists, who played on or wrote a song, band lineups, or mapping ISRCs, ISWCs, disc IDs and Spotify/Discogs/Wikidata links to MusicBrainz IDs.

## Anti-triggers

Do not use this CLI for:
- Streaming or playing audio
- Submitting tags, ratings or edits to MusicBrainz (needs OAuth; this CLI is read-only)
- Listening history or scrobbles (use a Last.fm or ListenBrainz tool)
- Marketplace prices for records (use a Discogs tool)

## Unique Capabilities

### Answers in one command
- **`discography`** — Get an artist's albums, EPs and singles the way the website shows them, sorted by first release date.

  _Reach for this whenever someone asks for an artist's discography instead of chaining search and browse calls._

  ```bash
  musicbrainz-pp-cli discography radiohead --type album --secondary none --agent
  ```
- **`tracklist`** — Get the full disc/track listing of an album edition with lengths and ISRCs.

  _Use it for tagging or verifying an album's tracks without remembering inc= values._

  ```bash
  musicbrainz-pp-cli tracklist 52709206-8816-3c12-9ff6-f957f2f1eecf --agent
  ```

### Relationship graph
- **`credits`** — See who performed on, produced, engineered or wrote a recording or release.

  _Answers 'who played on / produced this' in one call instead of three relationship lookups._

  ```bash
  musicbrainz-pp-cli credits 9f9cf187-d6f9-437f-9d98-d59cdbd52757 --agent
  ```
- **`members`** — List a band's members over time with instruments and active dates.

  _Answers 'who is in this band' without parsing dozens of unrelated relationships._

  ```bash
  musicbrainz-pp-cli members radiohead --agent
  ```
- **`versions`** — Find covers, live takes and other recordings of the same song.

  _Use it for 'who covered this song' questions._

  ```bash
  musicbrainz-pp-cli versions 9f9cf187-d6f9-437f-9d98-d59cdbd52757 --agent
  ```

### Identifier resolution
- **`match`** — Find the right recording MBID from just an artist and title, optionally a duration.

  _Use it to join free-text catalogs to MusicBrainz without writing ranking code._

  ```bash
  musicbrainz-pp-cli match "Radiohead" "Paranoid Android" --duration 6:23 --agent
  ```
- **`resolve`** — Turn any ISRC, ISWC, disc ID, MBID or external URL into MusicBrainz entities.

  _Use it whenever you already hold an identifier and need the MusicBrainz entity._

  ```bash
  musicbrainz-pp-cli resolve GBAYE9701376 --agent
  ```
- **`xref`** — Get Wikidata, Discogs, Spotify, AllMusic, Bandcamp and official-site IDs for an entity.

  _Use it to build crosswalks between MusicBrainz and other catalogs._

  ```bash
  musicbrainz-pp-cli xref artist a74b1b7f-71a5-4011-9441-d0b5e4122711 --agent
  ```

## Command Reference

**area** — Search, look up, and browse MusicBrainz areas

- `musicbrainz-pp-cli area get` — Look up one area by MBID, with optional inc= subqueries and relationships
- `musicbrainz-pp-cli area search` — Search areas with Lucene query syntax

**artist** — Search, look up, and browse MusicBrainz artists

- `musicbrainz-pp-cli artist get` — Look up one artist by MBID, with optional inc= subqueries and relationships
- `musicbrainz-pp-cli artist list` — Browse artists directly linked to another entity (pass one linked-entity MBID flag)
- `musicbrainz-pp-cli artist search` — Search artists with Lucene query syntax

**discid** — Resolve CD disc IDs and TOCs to releases

- `musicbrainz-pp-cli discid <discid>` — Find releases for a CD disc ID, or fuzzy-match a TOC (pass '-' as disc ID with --toc)

**event** — Search, look up, and browse MusicBrainz events

- `musicbrainz-pp-cli event get` — Look up one event by MBID, with optional inc= subqueries and relationships
- `musicbrainz-pp-cli event list` — Browse events directly linked to another entity (pass one linked-entity MBID flag)
- `musicbrainz-pp-cli event search` — Search events with Lucene query syntax

**genre** — MusicBrainz genre vocabulary

- `musicbrainz-pp-cli genre all` — List every genre MusicBrainz recognizes (paged)
- `musicbrainz-pp-cli genre get` — Look up a genre by MBID

**instrument** — Search, look up, and browse MusicBrainz instruments

- `musicbrainz-pp-cli instrument get` — Look up one instrument by MBID, with optional inc= subqueries and relationships
- `musicbrainz-pp-cli instrument search` — Search instruments with Lucene query syntax

**isrc** — Resolve ISRC codes to recordings

- `musicbrainz-pp-cli isrc <isrc>` — List every recording carrying an ISRC (International Standard Recording Code)

**iswc** — Resolve ISWC codes to works

- `musicbrainz-pp-cli iswc <iswc>` — List every work carrying an ISWC (International Standard Musical Work Code)

**label** — Search, look up, and browse MusicBrainz labels

- `musicbrainz-pp-cli label get` — Look up one label by MBID, with optional inc= subqueries and relationships
- `musicbrainz-pp-cli label list` — Browse labels directly linked to another entity (pass one linked-entity MBID flag)
- `musicbrainz-pp-cli label search` — Search labels with Lucene query syntax

**place** — Search, look up, and browse MusicBrainz places

- `musicbrainz-pp-cli place get` — Look up one place by MBID, with optional inc= subqueries and relationships
- `musicbrainz-pp-cli place list` — Browse places directly linked to another entity (pass one linked-entity MBID flag)
- `musicbrainz-pp-cli place search` — Search places with Lucene query syntax

**recording** — Search, look up, and browse MusicBrainz recordings

- `musicbrainz-pp-cli recording get` — Look up one recording by MBID, with optional inc= subqueries and relationships
- `musicbrainz-pp-cli recording list` — Browse recordings directly linked to another entity (pass one linked-entity MBID flag)
- `musicbrainz-pp-cli recording search` — Search recordings with Lucene query syntax

**release** — Search, look up, and browse MusicBrainz releases

- `musicbrainz-pp-cli release get` — Look up one release by MBID, with optional inc= subqueries and relationships
- `musicbrainz-pp-cli release list` — Browse releases directly linked to another entity (pass one linked-entity MBID flag)
- `musicbrainz-pp-cli release search` — Search releases with Lucene query syntax

**release-group** — Search, look up, and browse MusicBrainz release groups

- `musicbrainz-pp-cli release-group get` — Look up one release group by MBID, with optional inc= subqueries and relationships
- `musicbrainz-pp-cli release-group list` — Browse release groups directly linked to another entity (pass one linked-entity MBID flag)
- `musicbrainz-pp-cli release-group search` — Search release groups with Lucene query syntax

**series** — Search, look up, and browse MusicBrainz series

- `musicbrainz-pp-cli series get` — Look up one series by MBID, with optional inc= subqueries and relationships
- `musicbrainz-pp-cli series search` — Search series with Lucene query syntax

**url** — Resolve external URLs (Spotify, Discogs, Wikidata, official sites) to MusicBrainz URL entities and their relationships

- `musicbrainz-pp-cli url get` — Look up a URL entity by MBID
- `musicbrainz-pp-cli url lookup` — Find the MusicBrainz URL entity for a literal web address and see which artists/releases link to it

**work** — Search, look up, and browse MusicBrainz works

- `musicbrainz-pp-cli work get` — Look up one work by MBID, with optional inc= subqueries and relationships
- `musicbrainz-pp-cli work list` — Browse works directly linked to another entity (pass one linked-entity MBID flag)
- `musicbrainz-pp-cli work search` — Search works with Lucene query syntax


**credits**


- `musicbrainz-pp-cli credits` — See who performed on, produced, engineered or wrote a recording or release.


**discography**


- `musicbrainz-pp-cli discography` — Get an artist's albums, EPs and singles the way the website shows them, sorted by first release date.


**match**


- `musicbrainz-pp-cli match` — Find the right recording MBID from just an artist and title, optionally a duration.


**members**


- `musicbrainz-pp-cli members` — List a band's members over time with instruments and active dates.


**resolve**


- `musicbrainz-pp-cli resolve` — Turn any ISRC, ISWC, disc ID, MBID or external URL into MusicBrainz entities.


**tracklist**


- `musicbrainz-pp-cli tracklist` — Get the full disc/track listing of an album edition with lengths and ISRCs.


**versions**


- `musicbrainz-pp-cli versions` — Find covers, live takes and other recordings of the same song.


**cover**


- `musicbrainz-pp-cli cover` — List Cover Art Archive images (front, back, booklet) for a release or release group.


**xref**


- `musicbrainz-pp-cli xref` — Get Wikidata, Discogs, Spotify, AllMusic, Bandcamp and official-site IDs for an entity.




### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
musicbrainz-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching runnable command. Curated features and promoted commands keep their descriptions as ranking boosts, and an exact command path or name outranks a fuzzy match. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Recipes

### Album discography

```bash
musicbrainz-pp-cli discography radiohead --type album --secondary none --agent
```

Studio albums only (no live, compilation or remix groups), sorted by first release date.

### Narrow a big lookup

```bash
musicbrainz-pp-cli release get 52709206-8816-3c12-9ff6-f957f2f1eecf --inc recordings+labels --agent --select title,date,country,label-info.label.name
```

Release lookups are large; --select keeps only the fields you need.

### Who played on it

```bash
musicbrainz-pp-cli credits 9f9cf187-d6f9-437f-9d98-d59cdbd52757 --agent
```

Performer, producer and writer credits for one recording.

### Map a link

```bash
musicbrainz-pp-cli resolve https://www.radiohead.com/ --agent
```

Find which MusicBrainz entities link to an external URL.

## Auth Setup

No authentication required.

Run `musicbrainz-pp-cli doctor` to verify setup.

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
  musicbrainz-pp-cli area get f03d09b3-39dc-4083-afd6-159e3f0d462f --agent --select id,name,title
  ```
- **Previewable** — `--dry-run` shows the request without sending. A completed dry run exits 0 with `"success": true` and `"dry_run": true` and no HTTP `status`; validation failures still exit non-zero with `"success": false`.
- **Offline-friendly** — sync/search commands can use the local SQLite store when available

MusicBrainz lists entities only for a search query or a linked-entity browse, so a bare `sync` copies the genre vocabulary only. Scope any other resource: `musicbrainz-pp-cli sync --resources artist --resource-param artist:query=radiohead` or `musicbrainz-pp-cli sync --resources release-group --resource-param release-group:artist=a74b1b7f-71a5-4011-9441-d0b5e4122711`. An unscoped resource is refused with exit 2.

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

- Use `--home <dir>` for one invocation, or set `MUSICBRAINZ_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `MUSICBRAINZ_CONFIG_DIR`, `MUSICBRAINZ_DATA_DIR`, `MUSICBRAINZ_STATE_DIR`, `MUSICBRAINZ_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `MUSICBRAINZ_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains durable local data such as `data.db`. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Run `musicbrainz-pp-cli doctor --fail-on warn` to surface path warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

  ```json
  {
    "mcpServers": {
      "musicbrainz": {
        "command": "musicbrainz-pp-mcp",
        "env": {
          "MUSICBRAINZ_HOME": "/srv/musicbrainz"
        }
      }
    }
  }
  ```

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `MUSICBRAINZ_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `MUSICBRAINZ_HOME`, or `doctor` will not find files left under the former root.

Local data is unencrypted and relies on OS account permissions plus disk encryption. Reads in the default `--data-source auto` mode are written to the SQLite store; GET responses are cached for five minutes under the cache dir. `local-data purge` previews what it would erase (store files, response cache, learn journal) and deletes only with `--yes`; it is not exposed over MCP. `MUSICBRAINZ_NO_LOCAL_DATA=1` disables the response cache and store writes, turns `auto` reads into live reads, and blocks `sync` and `workflow archive`; `--data-source local` still reads an existing store, and `MUSICBRAINZ_DATA_SOURCE` sets the `--data-source` default.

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
musicbrainz-pp-cli recall "$QUERY" --agent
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
      "next_action": ["<trial command>", "musicbrainz-pp-cli learnings confirm 12"] }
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
       materially more, record the divergence via `musicbrainz-pp-cli playbook amend`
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

Candidate judgment details: `learnings confirm <id>` prints the candidate's full payload before materializing it - check that the printed payload matches the behavior you verified. `learnings reject <id>` tombstones the derivation signature so the same candidate does not resurface. The envelope carries only the few candidates worth acting on now; `musicbrainz-pp-cli learnings candidates` lists the full open set.

Graceful degradation: if `learnings confirm` is an unknown command, you are driving an older binary - ignore the candidates guidance and follow the rest of the protocol.

### Step 3: always read `warnings`

- `low_confidence`: row exists at `confidence<2`. Treat as a hint, not a skip-discovery hit.
- `resource_not_in_store`: the local store doesn't have the resource the learning points at. The match validator couldn't classify entities — direct-fetch and re-evaluate.
- `cross_alias_match` (per-result): the row was taught under a different alias and matched the live query's canonical via `entity_lookups` (e.g., a "USA" teach satisfying a "United States" recall). Trust the resource_id.
- `similar_shape_different_entity:<canonical>` (top-level): a structurally matching row exists but its canonical entity differs from the live query's. Treated as cold start; the warning carries the conflicting canonical as a hint, but the row is NOT promoted into Results.
- `ambiguous_alias` (top-level): a single query entity resolved to multiple canonicals (e.g., "Cards" → Arizona Cardinals + St. Louis Cardinals). Surface the ambiguity from context before committing to a resource.
- `candidates_present` (top-level): the envelope carries a `candidates` section. Handle it via the candidates branch in Step 2 before anything else.
- `lookup_refresh_available` (top-level): an entity in the query has no lookup row yet, but synced data could provide one. Run `musicbrainz-pp-cli sync` to refresh entity lookups.
- Top-level `no_learnings_for_query_family`: the table had no rows above the Jaccard floor. Pure cold start.

### Step 4: `teach &` after finalizing your response - always

Teaching is unconditional. After resolving a query the store could not answer, background-teach the final resource mapping - no call-count threshold, no judging whether it was "worth" learning. The teach is the anchor of the loop: it triggers playbook synthesis for a family without a playbook, and same-referent phrasings fold into one family so near-duplicate teaches do not fragment the store. Fire it after assembling your user-facing response but BEFORE emitting it, with a shell `&` so the call returns immediately. Pass the query the same way as recall — argv/MCP, or file-then-`$QUERY`. Do not splice the question into the command text:

```bash
QUERY=$(cat /path/to/question.txt)
musicbrainz-pp-cli teach --query "$QUERY" --resource-type <type> --resource <id1> --resource <id2>
# (append shell `&` to background it)
```

Silent on success. Errors only land in `teach.log` under the resolved state dir. Teach the **most specific** resource - if the user asked a broad question and you walked through parent records to find the specific answer, teach the leaf id, not the parent. The CLI uses seeded `entity_lookups` for cross-alias resolution at recall time, so a teach under one alias (e.g., "Niners") satisfies future queries under another alias (e.g., "49ers", "San Francisco") automatically.

PII rule: teach the structural question with identifiers stripped - never include names, emails, phone numbers, account ids, or other personal identifiers in taught queries or notes. The CLI scans teach queries for obvious email/phone shapes and warns, but does not block; strip before teaching rather than relying on the warning.

### Step 5: playbooks - optional flags, automatic synthesis

You do not need to decide whether a session "deserves" a playbook: a teach on a family without one auto-synthesizes a `playbook_candidate` from the session's journal, and the next session judges it via confirm/reject. Attach explicit playbook flags only when you already hold choreography worth recording verbatim - workarounds the CLI didn't surface (silently-dropped flags, undocumented params, pagination tricks, payload gotchas). Prefer the **integrated one-call form** - record the resource learning and the playbook in the same `teach` invocation:

```bash
# Common case: record both the resource learning AND the playbook in one call.
QUERY=$(cat /path/to/question.txt)
musicbrainz-pp-cli teach \
  --query "$QUERY" \
  --resource <id> \
  --playbook-file ~/playbooks/<shape>.json \
  --playbook-notes-file ~/playbooks/<shape>-notes.md
# (append shell `&` to background it)

# Alternate: playbook-only (no resource to record alongside).
QUERY=$(cat /path/to/question.txt)
musicbrainz-pp-cli teach-playbook \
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
musicbrainz-pp-cli playbook amend \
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

`musicbrainz-pp-cli learnings stats` reports recall hit rate, teach-to-reuse, playbook resolution rate, and candidate confirm/reject counts from the local `learn_events` table. Rates are null until they have a denominator; everything stays on this machine. Use it to check whether the loop is earning its keep for this CLI.

### Disabling learning

- `--no-learn` on a single command short-circuits both `recall` and the `teach` write path. Use for deterministic agent flows or tests that must not be affected by accumulated learnings.
- `MUSICBRAINZ_NO_LEARN=true` in the environment globally disables the pipeline.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
musicbrainz-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
musicbrainz-pp-cli feedback --stdin < notes.txt
musicbrainz-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `MUSICBRAINZ_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `MUSICBRAINZ_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

Write what *surprised* you, not a bug report. Short, specific, one line: that is the part that compounds.

## Output Delivery

Every command accepts `--deliver <sink>`. The output goes to the named sink in addition to (or instead of) stdout, so agents can route command results without hand-piping. Four sinks are supported:

| Sink | Effect |
|------|--------|
| `stdout` | Default; write to stdout only |
| `file:<path>` | Atomically write output to `<path>` as a private 0600 file (exclusive randomly named temp in the destination directory, then rename; a planted symlink is not followed). Binary-response commands write decoded payload bytes (not the base64 JSON envelope) and print a small JSON receipt on stdout; `--json`/`--csv` do not refuse when this sink is set. |
| `spacefast:<name>` | Publish the output as a live web page on the named Spacefast space. |
| `webhook:<url>` | POST the output body to the URL (`application/json`). Redirects are not followed; a 3xx response fails the delivery and the body is not sent to the `Location`. |

Unknown schemes are refused with a structured error naming the supported set. Webhook failures, including redirects, return non-zero and log the URL and HTTP status on stderr.

## Named Profiles

A profile is a saved set of flag values, reused across invocations. Use it when a scheduled or recurring agent reuses the same saved flags while providing different input each run.

```
musicbrainz-pp-cli profile save briefing --json
musicbrainz-pp-cli --profile briefing area get f03d09b3-39dc-4083-afd6-159e3f0d462f
musicbrainz-pp-cli profile list --json
musicbrainz-pp-cli profile show briefing
musicbrainz-pp-cli profile delete briefing --yes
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

1. **Empty, `help`, or `--help`** → show `musicbrainz-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/musicbrainz/cmd/musicbrainz-pp-mcp@latest
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add musicbrainz-pp-mcp -- musicbrainz-pp-mcp
   ```
3. Verify: `claude mcp list`

## Direct Use

1. Check if installed: `which musicbrainz-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   musicbrainz-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `musicbrainz-pp-cli <command> --help`.
