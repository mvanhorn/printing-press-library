---
name: pp-huntapi
description: "From a media URL to a local file or clean metadata in one command, with free pre-flight checks, credit-aware batches and a local job history. Trigger phrases: `download this video`, `get the audio from this YouTube link`, `how big is this video`, `how many HuntAPI credits are left`, `use huntapi`, `run huntapi`."
author: "Josselin"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - huntapi-pp-cli
    install:
      - kind: go
        bins: [huntapi-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/cmd/huntapi-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/media-and-entertainment/huntapi/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# HuntAPI — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `huntapi-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install huntapi --cli-only
   ```
2. Verify: `huntapi-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/cmd/huntapi-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Download video and audio from YouTube, TikTok, Instagram, X, Vimeo, Twitch, Reddit and more without running yt-dlp yourself. download waits for the job and saves the file, preflight filters a URL list for free before you spend credits, and history, spend and manifest keep the history the API itself does not.

## When to Use This CLI

Use this CLI when a task needs the video or audio file, or the metadata, of a public media URL (YouTube, TikTok, Instagram, Facebook, X, Vimeo, Twitch, Reddit, SoundCloud and others). It is the right choice for batch downloads where credits matter, for audio extraction ahead of transcription, and for keeping a record of which files came from which URLs.

## Anti-triggers

Do not use this CLI for:
- Do not use it to download private, deleted or age-restricted content; the API refuses those
- Do not use it for live-stream recording or clipping a time range other than a maximum duration
- Do not use it for transcription or summarization; download the audio and pass it to a speech-to-text tool

## Unique Capabilities

### From URL to file
- **`download`** — Turn a media URL into a saved video or audio file in one command: submit, wait with progress, save.

  _Reach for this when an agent needs the actual file for a URL: one call instead of three. A new download costs 1 credit; the same URL with the same options is reused for free (pass --force to pay again)._

  ```bash
  huntapi-pp-cli download 'https://www.youtube.com/watch?v=Z5YP8kznWZs' --audio --save ./media
  ```

### Credit-aware batches
- **`preflight`** — Check a list of URLs for free and drop unavailable, too long, too large or already-downloaded items before spending credits.

  _Run this before any batch so credits only go to URLs that will succeed and are not already downloaded._

  ```bash
  huntapi-pp-cli preflight urls.txt --max-duration 3600 --out kept.txt --agent
  ```
- **`reconcile`** — Refresh every unfinished job at once, save finished files and optionally retry failures under a credit cap.

  _Use this after a crash or lost webhooks to recover every job without re-submitting the ones that finished. --retry-failed spends 1 credit per resubmit, capped by --max-credits and your balance._

  ```bash
  huntapi-pp-cli reconcile --save ./media --retry-failed --max-credits 5
  ```

### Local state that compounds
- **`history`** — List the download jobs this CLI submitted or polled, with status, title and hosted file URL, even after a webhook was lost.

  _Use this to find earlier jobs and their file URLs without keeping your own ledger._

  ```bash
  huntapi-pp-cli history --status Running --since 7d --agent
  ```
- **`spend`** — See credits spent per day, week, endpoint or platform, your burn rate and how many days the balance lasts until renewal.

  _Use this to plan crawl size against the remaining credits and the renewal date._

  ```bash
  huntapi-pp-cli spend --by week --since 30d --agent
  ```
- **`manifest`** — Export one row per completed download with its source URL, title, channel, duration, hosted file URL, and local path and sha256 once saved.

  _Use this to hand a dataset or archive its provenance file in one step; --saved-only keeps only files saved to disk._

  ```bash
  huntapi-pp-cli manifest --since 7d --format jsonl
  ```

## Command Reference

**Endpoints (generated)**

- `huntapi-pp-cli audio --query <url>` — Submit an audio download (1 credit) and get a job id; follow it with `wait`.
- `huntapi-pp-cli video --query <url>` — Submit a video download (1 credit) and get a job id; follow it with `wait`.
- `huntapi-pp-cli huntapi-jobs <job-id>` — Read one job once: status, progress (0-100) and result.
- `huntapi-pp-cli media --query <url>` — Free: file size and full metadata for a media URL, nested under `metadata`.
- `huntapi-pp-cli usage` — Credit balance, subscription, packs and renewal date of your HuntAPI account.
- `huntapi-pp-cli stats --engine video` — Last-hour engine or endpoint health. Enabled per account: HTTP 403 (exit 4) means HuntAPI support has not activated it; your key is fine.

**Workflows (hand-built)**

- `huntapi-pp-cli download <url>` — Submit, wait with progress and save one URL. 1 credit for a new download; the same URL with the same options is reused for free (`--force` pays again).
- `huntapi-pp-cli wait <job-id>` — Block until a job finishes, then print or `--save` the file. Exit 0 completed, 2 rejected, 3 media not found, 5 failed or still running.
- `huntapi-pp-cli batch <file|-|url...>` — Download a URL list (or URLs passed as arguments) with bounded concurrency; reuses earlier downloads and stops at `--max-credits`, your balance, or a 402. Through MCP, pass the URLs: local list files are refused.
- `huntapi-pp-cli preflight <file|-|url...>` — Free check of a URL list: drops unavailable, too long, too large or already-downloaded URLs (same `--audio`, `--quality`, `--format` and `--download-type` as the next batch) and compares the rest with your balance.
- `huntapi-pp-cli history` — List the jobs this CLI submitted or polled (local store), with status, title and hosted file URL.
- `huntapi-pp-cli reconcile` — Re-poll unfinished jobs, `--save` finished files, and `--retry-failed` under a required `--max-credits`.
- `huntapi-pp-cli spend` — Jobs per day, week, endpoint or platform, burn rate, runway to renewal, and credits spent outside this CLI.
- `huntapi-pp-cli manifest` — One row per completed download: source URL, metadata, hosted file URL, local path and sha256 (`--saved-only`).

### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
huntapi-pp-cli which "download audio from a URL"
```

`which` resolves a natural-language capability query to the best matching command from this CLI's curated feature index. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Recipes

### Audio for a transcription pipeline

```bash
huntapi-pp-cli download 'https://www.youtube.com/watch?v=Z5YP8kznWZs' --audio --max-duration 1800 --save ./audio
```

Saves an mp3 capped at 30 minutes (1 credit). A later run with the same options reuses the job instead of paying again; different options, or --force, submit a new download.

### Filter a list before paying

```bash
huntapi-pp-cli preflight urls.txt --max-duration 3600 --out kept.txt
```

Free metadata check that drops unavailable, too long or already-downloaded URLs and compares the rest with your credits.

### Small metadata for an agent

```bash
huntapi-pp-cli media --query 'https://www.youtube.com/watch?v=Z5YP8kznWZs' --agent --select metadata.title,metadata.channel,metadata.duration,metadata.filesize_human,metadata.extractor
```

The metadata payload is wide and nested under metadata; --select keeps only the fields the agent needs.

### Recover after a crash

```bash
huntapi-pp-cli reconcile --save ./media
```

Re-polls every unfinished job and saves the files that finished meanwhile.

### Weekly credit check

```bash
huntapi-pp-cli spend --by week --since 30d
```

Shows spend per week, burn rate and days left until renewal.

## Auth Setup
Run `huntapi-pp-cli auth setup` to print the URL and steps for getting a key (add `--launch` to open the URL). Then set:

```bash
export HUNTAPI_API_KEY="<your-key>"
```
To persist credentials, use `echo "$TOKEN" | huntapi-pp-cli auth set-token`. Stored secrets live in `credentials.toml` under the data dir, not in `config.toml`.

Run `huntapi-pp-cli doctor` to verify setup.

## Agent Mode

Add `--agent` to any command. Expands to: `--json --compact --no-input --no-color`.

Global format flags share one contract on endpoint, workflow and `--deliver` paths:

- `--json` — one JSON document on stdout (progress lines go to stderr)
- `--compact` — keep identity/status/timestamp fields; does not change the document vs stream shape
- `--csv` / `--plain` — tabular rows (collection envelopes unwrap to the row array). `--csv` prefixes `'` on a cell or header key that starts with `=`, `+`, `-`, `@`, tab, CR, or LF (fullwidth `＝＋－＠` too) so a spreadsheet does not run it as a formula; a plain signed number such as `-5` or `+2.5e3` is unchanged.
- `--quiet` — one identity value per row, no envelope

- **Pipeable** — JSON on stdout, errors on stderr
- **Filterable** — `--select` keeps a subset of fields. Dotted paths descend into nested structures; arrays traverse element-wise. Critical for keeping context small on verbose APIs:

  ```bash
  huntapi-pp-cli huntapi-jobs 01JD8Q5V4ZK3 --agent --select args,completed_at,created_at
  ```
- **Previewable** — `--dry-run` shows the request without sending and exits 0. Workflow commands print `{"dry_run": true, "success": true, ...}`; endpoint commands print the request plus `{"meta": {"source": "dry-run"}, "results": {"dry_run": true}}`.
- **Local history** — `history`, `spend`, `manifest` and `preflight` read the local SQLite store that every download and job poll writes to; HuntAPI itself cannot list jobs
- **Non-interactive** — never prompts, every input is a flag
- **Explicit confirmation** — `--agent` does not imply `--yes`; pass `--yes` separately only after the target, arguments, and side effects are clear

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

- Use `--home <dir>` for one invocation, or set `HUNTAPI_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `HUNTAPI_CONFIG_DIR`, `HUNTAPI_DATA_DIR`, `HUNTAPI_STATE_DIR`, `HUNTAPI_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `HUNTAPI_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains `credentials.toml`, `data.db`, cookies, and auth sidecars. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Stored secrets live in `credentials.toml` under the data dir. Existing legacy `config.toml` secrets are read for compatibility and leave `config.toml` on the first auth write.
- Run `huntapi-pp-cli doctor --fail-on warn` to surface path and credential-location warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

  ```json
  {
    "mcpServers": {
      "huntapi": {
        "command": "huntapi-pp-mcp",
        "env": {
          "HUNTAPI_HOME": "/srv/huntapi"
        }
      }
    }
  }
  ```

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `HUNTAPI_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `HUNTAPI_HOME`, or `doctor` will not find credentials left under the former root.

Local data is unencrypted and relies on OS account permissions plus disk encryption. Reads in the default `--data-source auto` mode are written to the SQLite store; GET responses are cached for five minutes under the cache dir. `local-data purge` previews what it would erase (store files, response cache, learn journal) and deletes only with `--yes`; it is not exposed over MCP. `HUNTAPI_NO_LOCAL_DATA=1` disables the response cache and store writes, and turns `auto` reads into live reads (download reuse and history then see nothing); `--data-source local` still reads an existing store, and `HUNTAPI_DATA_SOURCE` sets the `--data-source` default.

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
huntapi-pp-cli recall "$QUERY" --agent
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
      "next_action": ["<trial command>", "huntapi-pp-cli learnings confirm 12"] }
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
       materially more, record the divergence via `huntapi-pp-cli playbook amend`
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

Candidate judgment details: `learnings confirm <id>` prints the candidate's full payload before materializing it - check that the printed payload matches the behavior you verified. `learnings reject <id>` tombstones the derivation signature so the same candidate does not resurface. The envelope carries only the few candidates worth acting on now; `huntapi-pp-cli learnings candidates` lists the full open set.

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
huntapi-pp-cli teach --query "$QUERY" --resource-type <type> --resource <id1> --resource <id2>
# (append shell `&` to background it)
```

Silent on success. Errors only land in `teach.log` under the resolved state dir. Teach the **most specific** resource - if the user asked a broad question and you walked through parent records to find the specific answer, teach the leaf id, not the parent. The CLI uses seeded `entity_lookups` for cross-alias resolution at recall time, so a teach under one alias (e.g., "Niners") satisfies future queries under another alias (e.g., "49ers", "San Francisco") automatically.

PII rule: teach the structural question with identifiers stripped - never include names, emails, phone numbers, account ids, or other personal identifiers in taught queries or notes. The CLI scans teach queries for obvious email/phone shapes and warns, but does not block; strip before teaching rather than relying on the warning.

### Step 5: playbooks - optional flags, automatic synthesis

You do not need to decide whether a session "deserves" a playbook: a teach on a family without one auto-synthesizes a `playbook_candidate` from the session's journal, and the next session judges it via confirm/reject. Attach explicit playbook flags only when you already hold choreography worth recording verbatim - workarounds the CLI didn't surface (silently-dropped flags, undocumented params, pagination tricks, payload gotchas). Prefer the **integrated one-call form** - record the resource learning and the playbook in the same `teach` invocation:

```bash
# Common case: record both the resource learning AND the playbook in one call.
QUERY=$(cat /path/to/question.txt)
huntapi-pp-cli teach \
  --query "$QUERY" \
  --resource <id> \
  --playbook-file ~/playbooks/<shape>.json \
  --playbook-notes-file ~/playbooks/<shape>-notes.md
# (append shell `&` to background it)

# Alternate: playbook-only (no resource to record alongside).
QUERY=$(cat /path/to/question.txt)
huntapi-pp-cli teach-playbook \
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
huntapi-pp-cli playbook amend \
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

`huntapi-pp-cli learnings stats` reports recall hit rate, teach-to-reuse, playbook resolution rate, and candidate confirm/reject counts from the local `learn_events` table. Rates are null until they have a denominator; everything stays on this machine. Use it to check whether the loop is earning its keep for this CLI.

### Disabling learning

- `--no-learn` on a single command short-circuits both `recall` and the `teach` write path. Use for deterministic agent flows or tests that must not be affected by accumulated learnings.
- `HUNTAPI_NO_LEARN=true` in the environment globally disables the pipeline.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
huntapi-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
huntapi-pp-cli feedback --stdin < notes.txt
huntapi-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `HUNTAPI_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `HUNTAPI_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

Write what *surprised* you, not a bug report. Short, specific, one line: that is the part that compounds.

## Output Delivery

Every command accepts `--deliver <sink>`. The output goes to the named sink in addition to (or instead of) stdout, so agents can route command results without hand-piping. Four sinks are supported:

| Sink | Effect |
|------|--------|
| `stdout` | Default; write to stdout only |
| `file:<path>` | Atomically write output to `<path>` as a private 0600 file (exclusive randomly named temp in the destination directory, then rename; a planted symlink is not followed). Binary-response commands write decoded payload bytes (not the base64 JSON envelope) and print a small JSON receipt on stdout; `--json`/`--csv` do not refuse when this sink is set. |
| `webhook:<url>` | POST the output body to the URL (`application/json`). Redirects are not followed; a 3xx response fails the delivery and the body is not sent to the `Location`. |
| `spacefast:<name>` | Publish the output as a live web page with that name (see `--deliver` help). |

Unknown schemes are refused with a structured error naming the supported set. Webhook failures, including redirects, return non-zero and log the URL and HTTP status on stderr.

## Named Profiles

A profile is a saved set of flag values, reused across invocations. Use it when a scheduled or recurring agent reuses the same saved flags while providing different input each run.

```
huntapi-pp-cli profile save briefing --json
huntapi-pp-cli --profile briefing huntapi-jobs 01JD8Q5V4ZK3
huntapi-pp-cli profile list --json
huntapi-pp-cli profile show briefing
huntapi-pp-cli profile delete briefing --yes
```

Explicit flags always win over profile values; profile values win over defaults. `agent-context` lists all available profiles under `available_profiles` so introspecting agents discover them at runtime.

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 2 | Usage error (wrong arguments) |
| 3 | Resource not found |
| 4 | Authentication required, or `stats` not enabled for the account (HTTP 403) |
| 5 | API error (upstream issue), out of credits (HTTP 402), job failed or still running |
| 7 | Rate limited (wait and retry) |
| 10 | Config error |

## Argument Parsing

Parse `$ARGUMENTS`:

1. **Empty, `help`, or `--help`** → show `huntapi-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/cmd/huntapi-pp-mcp@latest
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add huntapi-pp-mcp -- huntapi-pp-mcp
   ```
3. Verify: `claude mcp list`

For a remote host, `huntapi-pp-mcp --transport http` requires `HUNTAPI_MCP_HTTP_TOKEN` set to at least 32 characters (callers send `Authorization: Bearer <token>`; `openssl rand -hex 32` prints 64 hex characters and meets that minimum), binds `127.0.0.1:7777` by default, and needs `--tls-cert`/`--tls-key` for any non-loopback `--addr`. Requests with no `Origin` header are accepted. Loopback origins are accepted; any other `Origin` is refused unless listed in `HUNTAPI_MCP_HTTP_ALLOWED_ORIGINS` (comma-separated `scheme://host[:port]` values). `HUNTAPI_MCP_READ_ONLY=1` drops mirrored write commands (local-write commands that only touch the CLI's own learn store stay) and makes the raw execute tool refuse state-changing calls.

## Direct Use

1. Check if installed: `which huntapi-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   huntapi-pp-cli download 'https://www.youtube.com/watch?v=Z5YP8kznWZs' --audio --agent
   ```
4. If ambiguous, drill into subcommand help: `huntapi-pp-cli <command> --help`.
