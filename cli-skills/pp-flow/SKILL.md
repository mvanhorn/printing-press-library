---
name: pp-flow
description: "Your Flow projects, media and credits from the terminal, with no browser: plus charge audits, batch cost checks and lockout pacing Flow itself never shows. Trigger phrases: `check my flow credits`, `download my flow videos`, `was I charged for the failed generation`, `how many veo clips can I make`, `use flow-pp-cli`, `run google flow cli`."
author: "github-actionsbot"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - flow-pp-cli
    install:
      - kind: go
        bins: [flow-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/cmd/flow-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/media-and-entertainment/flow/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# Google Flow — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `flow-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install flow --cli-only
   ```
2. Verify: `flow-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.12 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/cmd/flow-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Reads Flow over the same batchexecute calls the web app makes, using your own Google cookies, and mirrors projects and media into a local SQLite store. On top: `reconcile` compares recorded balance snapshots to say whether failed generations were charged, `queue estimate` prices a batch before you spend, and `pace` estimates how close you are to an 'unusual activity' lockout. It never submits generations: `queue handoff` hands a prepared queue to Flow in your browser.

## When to Use This CLI

Use this CLI to inspect a Google Flow account from a script or agent: credits, projects, media status, downloads, and cost questions. It is the right tool for auditing charges, pricing a planned batch, waiting on running generations and bulk-downloading results.

## Anti-triggers

Do not use this CLI for:
- Do not use it to generate media headlessly; generation is handed off to the user's browser
- Do not use it for the official Gemini API / Vertex Veo models; use those SDKs
- Do not use it to edit images or videos; use Flow's web editor

## Unique Capabilities

### Credits you can account for
- **`reconcile`** — See which failed or stuck generations may have cost you credits, with a charged yes/no/maybe verdict backed by recorded balance snapshots (maybe when there are none).

  _Reach for this when a user asks whether a failed Flow generation was charged._

  ```bash
  flow-pp-cli reconcile --since 7d --agent
  ```
- **`queue estimate`** — Price a prepared batch (queue file) against your live balance and catch retired models, plan gaps and bad durations before spending; prices assume the top tier unless --tier is set.

  _Use before handing off a batch, to know if it fits the balance and will be accepted._

  ```bash
  flow-pp-cli queue estimate shots.json --agent
  ```
- **`credits runway`** — See how many seconds or clips your balance buys on each model you can use and how much is at risk at the next refresh; prices assume the top tier unless --tier is set.

  _Use before planning any generation, to know what is affordable today._

  ```bash
  flow-pp-cli credits runway --agent
  ```
- **`spend`** — Estimated credits by project, model or week from synced media, priced at current catalog prices, with failed attempts and re-rolls broken out.

  _Use for per-client or per-week cost questions._

  ```bash
  flow-pp-cli spend --by project --since 30d --agent
  ```

### Batch production loop
- **`watch`** — Wait on every running generation at once and see which finish, fail, or stay in flight longer than --stale (flagged as stuck).

  _Use when generations were just submitted and the agent must know when they are done._

  ```bash
  flow-pp-cli watch --stale 30m --timeout 20m --agent
  ```
- **`queue collect`** — After submitting a queue in the browser, attach each produced clip to its queue item and list items that never produced anything.

  _Use after a hand-off to find out which planned shots exist and which must be retried._

  ```bash
  flow-pp-cli queue collect shots.json --agent
  ```
- **`pace`** — Estimate how close you are to Flow's 'unusual activity' lockout and the earliest safe next submit, from the submits this CLI has recorded.

  _Use before a burst of submits to avoid a 20-minute lockout._

  ```bash
  flow-pp-cli pace --agent
  ```

## Discovery Signals

This CLI was generated with browser-observed traffic context.
- Capture coverage: 68 API entries from 257 total network entries
- Protocols: google_batchexecute (95% confidence), rpc_envelope (90% confidence), ssr_embedded_data (85% confidence), rest_json (75% confidence), html_scrape (55% confidence)
- Auth signals: api_key — headers: X-Goog-Api-Key; api_key — query: auth, authuser, key
- Generation hints: has_rpc_envelope, weak_schema_confidence
- Candidate command ideas: create_GetAsyncData — Derived from observed POST /$rpc/google.internal.onegoogle.asyncdata.v1.AsyncDataService/GetAsyncData traffic.; create_batchexecute — Derived from observed POST /_/{__id}/data/batchexecute traffic.; create_log — Derived from observed POST /log traffic.; create_startup_config — Derived from observed POST /v1/survey/startup_config traffic.; create_trigger — Derived from observed POST /v1/survey/trigger traffic.; get_manifest.json — Derived from observed GET /_/{__id}/manifest.json traffic.
- Caveats: empty_payload: API-looking request returned an empty or null payload; schema confidence is weak.; empty_payload: API-looking request returned an empty or null payload; schema confidence is weak.; empty_payload: API-looking request returned an empty or null payload; schema confidence is weak.; empty_payload: API-looking request returned an empty or null payload; schema confidence is weak.; empty_payload: API-looking request returned an empty or null payload; schema confidence is weak.; raw_protocol_envelope: Response contains raw RPC transport markers that should be decoded before user-facing output.; raw_protocol_envelope: Response contains raw RPC transport markers that should be decoded before user-facing output.; raw_protocol_envelope: Response contains raw RPC transport markers that should be decoded before user-facing output.; raw_protocol_envelope: Response contains raw RPC transport markers that should be decoded before user-facing output.; raw_protocol_envelope: Response contains raw RPC transport markers that should be decoded before user-facing output.

`--ca-cert`, `FLOW_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `FLOW_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. `doctor` reports the trust in use and names the setting that fixes a chain or hostname failure.

## Command Reference

**credits** — Flow credit balance and daily allowance

- `flow-pp-cli credits` — Show remaining credits, daily allowance and next refresh (rpcid nzlxg)

**media** — Images, videos and queue records inside a project

- `flow-pp-cli media get` — Status and signed download URL of one generation by workflow id (rpcid as29s)
- `flow-pp-cli media list` — List a project's media and in-flight generations (rpcid Zzl0ze)
- `flow-pp-cli media restore` — Restore media from Trash (rpcid pGCYOe; no credits)
- `flow-pp-cli media trash` — Move media to Trash (rpcid pGCYOe; no credits)

**models** — Model catalog and your plan's entitlements

- `flow-pp-cli models entitlements` — Models and features enabled for your account (rpcid yBhWQ)
- `flow-pp-cli models list` — List image/video/audio models with retirement dates (rpcid HTrJv)

**projects** — Flow projects

- `flow-pp-cli projects create` — Create an empty project (rpcid jHPbke; no credits, not idempotent)
- `flow-pp-cli projects get` — Show one project (rpcid ngNC2)
- `flow-pp-cli projects list` — List your Flow projects, newest first (rpcid UpteDb)

**sessions** — Flow agent chat sessions of a project

- `flow-pp-cli sessions <project_id>` — List agent sessions in a project (rpcid mrlkwd)

**styles** — Style presets

- `flow-pp-cli styles` — List style presets (rpcid orwuxb)

**tools** — Flow Tools (quick-flow templates)

- `flow-pp-cli tools` — List Flow Tools (rpcid tRARke)


**credits**


- `flow-pp-cli credits runway` — See how many seconds or clips your balance buys on each model you can use and how much is at risk at the next refresh; prices assume the top tier unless --tier is set.


**pace**


- `flow-pp-cli pace` — Estimate how close you are to Flow's 'unusual activity' lockout and the earliest safe next submit, from the submits this CLI has recorded.


**queue**


- `flow-pp-cli queue estimate` — Price a prepared batch (queue file) against your live balance and catch retired models, plan gaps and bad durations before spending; prices assume the top tier unless --tier is set.

- `flow-pp-cli queue collect` — After submitting a queue in the browser, attach each produced clip to its queue item and list items that never produced anything.


**reconcile**


- `flow-pp-cli reconcile` — See which failed or stuck generations may have cost you credits, with a charged yes/no/maybe verdict backed by recorded balance snapshots (maybe when there are none).


**spend**


- `flow-pp-cli spend` — Estimated credits by project, model or week from synced media, priced at current catalog prices, with failed attempts and re-rolls broken out.


**watch**


- `flow-pp-cli watch` — Wait on every running generation at once and see which finish, fail, or stay in flight longer than --stale (flagged as stuck).


**auth**

- `flow-pp-cli auth login` — Store Flow session cookies: `--browser [chrome|brave|edge|arc|chromium]` reads the browser (on macOS all five, natively), `--cookies-file <path>` imports a Playwright storage-state JSON or raw Cookie header file
- `flow-pp-cli auth status` — Show whether cookies are configured and where they come from
- `flow-pp-cli auth logout` — Clear stored cookies

**media download**

- `flow-pp-cli media download` — Download finished images and videos to `<out>/<project>/<workflow_id>.<ext>`; bulk with `--all` (after `sync`) or `--project`, resumable

**queue add / handoff**

- `flow-pp-cli queue add` — Append planned generations to a local queue file (created if missing); no network call
- `flow-pp-cli queue handoff` — Print pending items in submit order, mark them handed off, and with `--open` open the project in your browser; submits nothing. It warns about items the cached model catalog rejects; `--strict` refuses to hand off when any item fails that check

## Generation and known limits

- This CLI never submits a generation. Flow requires a single-use reCAPTCHA token that only its own page mints, so the path is `queue add` → `queue estimate` → `queue handoff --open` (you submit in the browser) → `watch` → `queue collect`.
- Your plan tier is not readable, so `credits runway`, `queue estimate`, `spend`, and `reconcile` price every model at the most expensive tier it is offered on unless you pass `--tier 1|2|3`.
- `reconcile` verdicts rely on balance snapshots that this CLI records on every balance read (`credits`, `credits runway`, `queue estimate`). Without a snapshot before and after a generation, the verdict is `maybe`.
- Live reads are cached locally for `reconcile`, `pace` and `spend`: every successful balance, project, media-listing and status read (including `--data-source live` and read-only MCP calls) records a credit snapshot or media row in the local store (or the `--db` file `sync` was given); with `FLOW_NO_LOCAL_DATA=1` nothing is recorded and no store is created. Signed media URLs are never stored: the first time this version opens a store it removes any an older version saved, from the rows and the search index. A `reconcile` "yes, charged" also needs every stored project's media listed (`sync`) after the balance snapshot that follows the generation; otherwise the verdict is `maybe` and says how many projects are stale (`sync --max-projects` must cover them all).
- `pace` and `spend` see only what the local store recorded; run `sync` first when you generated from elsewhere. `spend` uses current catalog prices, so its numbers are estimates.
- `media download` saves each file in the format Flow serves it (usually MP4, JPG or PNG). It has no GIF export and no upscale.
- `auth login --browser` reads Chrome, Brave, Edge, Arc and Chromium directly on macOS only. On other systems it reads Chrome through a cookie tool; for any other browser there, export the cookies to a file and use `--cookies-file`.


## Freshness Contract

This printed CLI owns bounded freshness only for registered store-backed read command paths. In `--data-source auto` mode, those paths check `sync_state` and may run a bounded refresh before reading local data. `--data-source local` never refreshes. `--data-source live` reads the API and does not mutate the local store. Set `FLOW_NO_AUTO_REFRESH=1` to skip the freshness hook without changing source selection.

Covered paths:

- `flow-pp-cli projects`
- `flow-pp-cli projects get`
- `flow-pp-cli projects list`

When JSON output uses the generated provenance envelope, freshness metadata appears at `meta.freshness`. Treat it as current-cache freshness for the covered command path, not a guarantee of complete historical backfill or API-specific enrichment.

### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
flow-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching runnable command. Curated features and promoted commands keep their descriptions as ranking boosts, and an exact command path or name outranks a fuzzy match. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Recipes

### Was I charged for failures this week?

```bash
flow-pp-cli reconcile --since 7d --agent
```

Lists failed or stuck generations with a charged yes/no/maybe verdict, the balance snapshots around each and the unexplained drop. Without recorded 'credits' snapshots the verdict is maybe.

### Model catalog, narrowed

```bash
flow-pp-cli models list --agent --select name,family,kind,available,retires_on
```

Each model carries every variant's per-tier prices; --select keeps only the fields an agent needs.

### Price a batch before handing it off

```bash
flow-pp-cli queue estimate shots.json
```

Flags retired models, plan gaps and duration errors and says if the balance covers it; prices assume the most expensive tier unless --tier is set.

### Pull every finished clip

```bash
flow-pp-cli media download --all --out ./flow
```

Bulk download of every finished item in the local store (run sync first), skipping files already on disk. Saves the file Flow serves; no GIF or upscale export.

## Auth Setup

Flow has no official API; this CLI uses your Google session cookies. Run `flow-pp-cli auth login --browser` to read them from your browser. On macOS it reads Chrome, Brave, Edge, Arc and Chromium directly (it asks the Keychain for the browser's Safe Storage key) and picks the signed-in profile; `--browser brave` names one browser and `--profile` picks a profile by folder or display name. Elsewhere, or as a fallback, it reads Chrome through pycookiecheat, cookies, or cookie-scoop-cli; `--chrome` is short for `--browser chrome`. For any other browser, export the flow.google.com cookies as a Playwright storage-state JSON or a raw Cookie header file and run `flow-pp-cli auth login --cookies-file <path>`; cookie-editor JSON arrays and Netscape cookies.txt files are not parsed. Or set FLOW_COOKIES to the Cookie header. The `auth status` subcommand shows where the cookies come from (it exits 4 when none are set), and `auth logout` clears stored cookies. Each run scrapes the page's CSRF token itself. Generating media needs a reCAPTCHA token only Flow's page can mint, so the CLI never submits generations: `queue handoff` prints the queue and, with `--open`, opens Flow in your browser.

Run `flow-pp-cli doctor` to verify setup.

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
  flow-pp-cli credits --agent --select balance,refresh_at
  ```
- **Previewable** — `--dry-run` shows the request without sending. A completed dry run exits 0 with `"success": true` and `"dry_run": true` and no HTTP `status`; validation failures still exit non-zero with `"success": false`.
- **Offline-friendly** — sync/search commands can use the local SQLite store when available
- **Non-interactive** — never prompts, every input is a flag
- **Explicit confirmation** — `--agent` does not imply `--yes`; pass `--yes` separately only after the target, arguments, and side effects are clear
- **Explicit retries** — use `--idempotent` only when an already-existing create should count as success

### Response envelope

Commands that read from the local store or the API wrap output in a provenance envelope:

```json
{
  "meta": {"source": "live" | "local", "synced_at": "...", "reason": "..."},
  "results": <data>
}
```

Parse `.results` for data and `.meta.source` to know whether it's live or local. A human-readable `N results (live)` summary is printed to stderr only when stdout is a terminal AND no machine-format flag (`--json`, `--csv`, `--compact`, `--quiet`, `--plain`, `--select`) is set — piped/agent consumers and explicit-format runs get pure JSON on stdout.

On a single list page, `meta.count` is the response `count` when that field is a non-negative integer, and the collection total otherwise. When the response has both a page-size `count` and a separate total, `meta.count` stays the page size and `meta.total_count` is that total. `meta.total_count` stays unset when the response has only one of them.

## Paths and state

Agents should treat the CLI's path resolver as part of the runtime contract:

- Use `--home <dir>` for one invocation, or set `FLOW_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `FLOW_CONFIG_DIR`, `FLOW_DATA_DIR`, `FLOW_STATE_DIR`, `FLOW_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `FLOW_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains `credentials.toml`, `data.db`, cookies, and auth sidecars. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Stored secrets live in `credentials.toml` under the data dir. Existing legacy `config.toml` secrets are read for compatibility and leave `config.toml` on the first auth write.
- Run `flow-pp-cli doctor --fail-on warn` to surface path and credential-location warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

  ```json
  {
    "mcpServers": {
      "flow": {
        "command": "flow-pp-mcp",
        "env": {
          "FLOW_HOME": "/srv/flow"
        }
      }
    }
  }
  ```

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `FLOW_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `FLOW_HOME`, or `doctor` will not find credentials left under the former root.

Local data is unencrypted and relies on OS account permissions plus disk encryption. Reads in the default `--data-source auto` mode are written to the SQLite store; GET responses are cached for five minutes under the cache dir. `local-data purge` previews what it would erase (store files, response cache, learn journal) and deletes only with `--yes`; it is not exposed over MCP. `FLOW_NO_LOCAL_DATA=1` disables the response cache and store writes, turns `auto` reads into live reads, and blocks `sync` and `workflow archive`; `--data-source local` still reads an existing store, and `FLOW_DATA_SOURCE` sets the `--data-source` default.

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
flow-pp-cli recall "$QUERY" --agent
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
      "next_action": ["<trial command>", "flow-pp-cli learnings confirm 12"] }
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
       materially more, record the divergence via `flow-pp-cli playbook amend`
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

Candidate judgment details: `learnings confirm <id>` prints the candidate's full payload before materializing it - check that the printed payload matches the behavior you verified. `learnings reject <id>` tombstones the derivation signature so the same candidate does not resurface. The envelope carries only the few candidates worth acting on now; `flow-pp-cli learnings candidates` lists the full open set.

Graceful degradation: if `learnings confirm` is an unknown command, you are driving an older binary - ignore the candidates guidance and follow the rest of the protocol.

### Step 3: always read `warnings`

- `low_confidence`: row exists at `confidence<2`. Treat as a hint, not a skip-discovery hit.
- `resource_not_in_store`: the local store doesn't have the resource the learning points at. The match validator couldn't classify entities — direct-fetch and re-evaluate.
- `cross_alias_match` (per-result): the row was taught under a different alias and matched the live query's canonical via `entity_lookups` (e.g., a "USA" teach satisfying a "United States" recall). Trust the resource_id.
- `similar_shape_different_entity:<canonical>` (top-level): a structurally matching row exists but its canonical entity differs from the live query's. Treated as cold start; the warning carries the conflicting canonical as a hint, but the row is NOT promoted into Results.
- `ambiguous_alias` (top-level): a single query entity resolved to multiple canonicals (e.g., "Cards" → Arizona Cardinals + St. Louis Cardinals). Surface the ambiguity from context before committing to a resource.
- `candidates_present` (top-level): the envelope carries a `candidates` section. Handle it via the candidates branch in Step 2 before anything else.
- `lookup_refresh_available` (top-level): an entity in the query has no lookup row yet, but synced data could provide one. Run `flow-pp-cli sync` to refresh entity lookups.
- Top-level `no_learnings_for_query_family`: the table had no rows above the Jaccard floor. Pure cold start.

### Step 4: `teach &` after finalizing your response - always

Teaching is unconditional. After resolving a query the store could not answer, background-teach the final resource mapping - no call-count threshold, no judging whether it was "worth" learning. The teach is the anchor of the loop: it triggers playbook synthesis for a family without a playbook, and same-referent phrasings fold into one family so near-duplicate teaches do not fragment the store. Fire it after assembling your user-facing response but BEFORE emitting it, with a shell `&` so the call returns immediately. Pass the query the same way as recall — argv/MCP, or file-then-`$QUERY`. Do not splice the question into the command text:

```bash
QUERY=$(cat /path/to/question.txt)
flow-pp-cli teach --query "$QUERY" --resource-type <type> --resource <id1> --resource <id2>
# (append shell `&` to background it)
```

Silent on success. Errors only land in `teach.log` under the resolved state dir. Teach the **most specific** resource - if the user asked a broad question and you walked through parent records to find the specific answer, teach the leaf id, not the parent. The CLI uses seeded `entity_lookups` for cross-alias resolution at recall time, so a teach under one alias (e.g., "Niners") satisfies future queries under another alias (e.g., "49ers", "San Francisco") automatically.

PII rule: teach the structural question with identifiers stripped - never include names, emails, phone numbers, account ids, or other personal identifiers in taught queries or notes. The CLI scans teach queries for obvious email/phone shapes and warns, but does not block; strip before teaching rather than relying on the warning.

### Step 5: playbooks - optional flags, automatic synthesis

You do not need to decide whether a session "deserves" a playbook: a teach on a family without one auto-synthesizes a `playbook_candidate` from the session's journal, and the next session judges it via confirm/reject. Attach explicit playbook flags only when you already hold choreography worth recording verbatim - workarounds the CLI didn't surface (silently-dropped flags, undocumented params, pagination tricks, payload gotchas). Prefer the **integrated one-call form** - record the resource learning and the playbook in the same `teach` invocation:

```bash
# Common case: record both the resource learning AND the playbook in one call.
QUERY=$(cat /path/to/question.txt)
flow-pp-cli teach \
  --query "$QUERY" \
  --resource <id> \
  --playbook-file ~/playbooks/<shape>.json \
  --playbook-notes-file ~/playbooks/<shape>-notes.md
# (append shell `&` to background it)

# Alternate: playbook-only (no resource to record alongside).
QUERY=$(cat /path/to/question.txt)
flow-pp-cli teach-playbook \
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
flow-pp-cli playbook amend \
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

`flow-pp-cli learnings stats` reports recall hit rate, teach-to-reuse, playbook resolution rate, and candidate confirm/reject counts from the local `learn_events` table. Rates are null until they have a denominator; everything stays on this machine. Use it to check whether the loop is earning its keep for this CLI.

### Disabling learning

- `--no-learn` on a single command short-circuits both `recall` and the `teach` write path. Use for deterministic agent flows or tests that must not be affected by accumulated learnings.
- `FLOW_NO_LEARN=true` in the environment globally disables the pipeline.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
flow-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
flow-pp-cli feedback --stdin < notes.txt
flow-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `FLOW_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `FLOW_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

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
flow-pp-cli profile save briefing --json
flow-pp-cli --profile briefing credits
flow-pp-cli profile list --json
flow-pp-cli profile show briefing
flow-pp-cli profile delete briefing --yes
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
| 6 | Partial failure |
| 7 | Rate limited (wait and retry) |
| 10 | Config error |

## Argument Parsing

Parse `$ARGUMENTS`:

1. **Empty, `help`, or `--help`** → show `flow-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/cmd/flow-pp-mcp@latest
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add flow-pp-mcp -- flow-pp-mcp
   ```
3. Verify: `claude mcp list`

## Direct Use

1. Check if installed: `which flow-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   flow-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `flow-pp-cli <command> --help`.
