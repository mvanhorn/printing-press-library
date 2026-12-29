---
name: pp-capturekit
description: "Screenshots, PDFs, page content and AI page analysis for any URL, plus visual diffs, Markdown corpora and a local history that stops you paying twice for the same capture. Trigger phrases: `screenshot this website`, `capture a full page PDF of`, `what changed on this page`, `convert this page to markdown`, `analyze this website`, `use capturekit`, `run capturekit`."
author: "Josselin"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - capturekit-pp-cli
    install:
      - kind: go
        bins: [capturekit-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/cmd/capturekit-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/developer-tools/capturekit/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# CaptureKit — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `capturekit-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install capturekit --cli-only
   ```
2. Verify: `capturekit-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/cmd/capturekit-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Every CaptureKit endpoint as a typed command: capture (PNG, JPEG, WebP, PDF with device presets, full page, element selectors, ad and cookie-banner removal), content, analyze and website (a plain HTTP fetch of one page). On top: shot and matrix reuse identical captures, diff and page-diff tell you what changed since the last run, markdown writes LLM-ready files, and batch, leads and spend handle URL lists and credits.

## When to Use This CLI

Use this CLI when an agent needs a screenshot or PDF of a public web page on disk, structured page metadata and links, clean Markdown of a page, or an AI summary of a website, without running a local browser. It also fits recurring checks: visual or content changes since the last run, responsive captures across devices, and lead enrichment over a list of domains.

## Anti-triggers

Do not use this CLI for:
- Pages behind a login or that need clicks and form input before capture
- Crawling a whole site link by link
- Screenshots of the local desktop or native app windows
- Pixel-perfect visual regression baselines that need a local browser under your control

## Unique Capabilities

### Change detection
- **`diff`** — Re-capture a page and see whether it looks different from its last screenshot, with a pixel-difference ratio and an optional highlight image (pixels for PNG and JPEG, a hash check for WebP and PDF; the first run stores the baseline).

  _Reach for it when an agent must answer 'did this page change visually' without comparing images by eye._

  ```bash
  capturekit-pp-cli diff https://capturekit.dev --threshold 0.01 --json
  ```
- **`page-diff`** — See which title, description, favicon, og:image and links changed on a page since the last fetch.

  _Answers 'what changed on this competitor page since last week' in one structured call._

  ```bash
  capturekit-pp-cli page-diff https://capturekit.dev --json
  ```
- **`history`** — List every capture, content or analyze fetch and detected change recorded for a URL or host.

  _Lets an agent check what it already has before spending credits again._

  ```bash
  capturekit-pp-cli history capturekit.dev --json
  ```

### Capture without waste
- **`shot`** — Save a screenshot or PDF of one URL to a well-named file, reusing an identical recent capture instead of paying again.

  _The default way for an agent to get one screenshot on disk with predictable naming and no duplicate spend._

  ```bash
  capturekit-pp-cli shot https://capturekit.dev --device iphone_14_pro --reuse-within 24h --json
  ```
- **`matrix`** — Screenshot one URL across several device presets and viewports at once into a dated folder with a manifest.

  _One command for responsive QA evidence across phones, tablets and desktop sizes._

  ```bash
  capturekit-pp-cli matrix https://capturekit.dev --devices iphone_14_pro,ipad --viewports 1280x800 --json
  ```
- **`spend`** — See credits this CLI spent by endpoint, day or domain and whether the account balance lasts until renewal.

  _Check before a large batch whether the credits will last._

  ```bash
  capturekit-pp-cli spend --by endpoint --json
  ```

### Page data for pipelines
- **`markdown`** — Turn URLs into Markdown files with provenance front matter; unchanged pages leave their files untouched, though each URL still costs one credit.

  _Use it to feed web pages into an LLM or RAG pipeline as clean files instead of JSON blobs._

  ```bash
  capturekit-pp-cli markdown https://capturekit.dev --dir corpus --json
  ```
- **`leads`** — Export emails and phone numbers found by earlier AI page analyses as one deduplicated row per contact, ready for a CRM. Reads the local store only; run analyze or batch analyze first.

  _Turns a batch of analyze calls into CRM-ready rows without hand-flattening nested arrays._

  ```bash
  capturekit-pp-cli leads --since 30d --csv
  ```

## Command Reference

**analyze**

- `capturekit-pp-cli analyze` — AI analysis of a page: summary, value proposition, target audience, key features, categories, use cases

**capture**

- `capturekit-pp-cli capture` — Capture a web page as PNG, JPEG, WebP or PDF (1 credit).

**capturekit-jobs**

- `capturekit-pp-cli capturekit-jobs <id>` — Status, progress (0-100) and result of a job started with --is-async. Free.

**content**

- `capturekit-pp-cli content` — Extract a page's metadata (title, description, favicon, og:image), internal, external and social links

**stats**

- `capturekit-pp-cli stats` — Success rate and average response time over the last hour for an engine or endpoint (not scoped to your account).

**usage**

- `capturekit-pp-cli usage` — Credits remaining, subscription, packs, key quotas, rate limits and renewal date. Free.

**website**

- `capturekit-pp-cli website` — Fetch a page with a plain HTTP request, no browser rendering (1 credit). Fast for HTML, metadata and link extraction.

**batch, request, wait**

- `capturekit-pp-cli batch <capture|content|analyze> [url...]` — Run one endpoint over a URL list with --concurrency, a --max-credits cap, reuse of recent results and a resumable manifest.json.
- `capturekit-pp-cli request <path>` — Raw GET or POST to any CaptureKit path with --param and --body; -o for binary output.
- `capturekit-pp-cli wait <job_id>` — Poll an async job started with --is-async until it finishes, then print its result.


**diff**


- `capturekit-pp-cli diff` — Re-capture a page and see whether it looks different from its last screenshot, with a pixel-difference ratio and an optional highlight image (pixels for PNG and JPEG, a hash check for WebP and PDF; the first run stores the baseline).


**history**


- `capturekit-pp-cli history` — List every capture, content or analyze fetch and detected change recorded for a URL or host.


**leads**


- `capturekit-pp-cli leads` — Export emails and phone numbers found by earlier AI page analyses as one deduplicated row per contact, ready for a CRM. Reads the local store only; run analyze or batch analyze first.


**markdown**


- `capturekit-pp-cli markdown` — Turn URLs into Markdown files with provenance front matter; unchanged pages leave their files untouched, though each URL still costs one credit.


**matrix**


- `capturekit-pp-cli matrix` — Screenshot one URL across several device presets and viewports at once into a dated folder with a manifest.


**page-diff**


- `capturekit-pp-cli page-diff` — See which title, description, favicon, og:image and links changed on a page since the last fetch.


**shot**


- `capturekit-pp-cli shot` — Save a screenshot or PDF of one URL to a well-named file, reusing an identical recent capture instead of paying again.


**spend**


- `capturekit-pp-cli spend` — See credits this CLI spent by endpoint, day or domain and whether the account balance lasts until renewal.




### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
capturekit-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching runnable command. Curated features and promoted commands keep their descriptions as ranking boosts, and an exact command path or name outranks a fuzzy match. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Recipes

### Full-page PDF of an article

```bash
capturekit-pp-cli shot https://capturekit.dev/blog --format pdf --full-page
```

One credit, or free when an identical capture from the last 24h is on disk; the file name is derived from the URL and options.

### Narrow a page analysis to what matters

```bash
capturekit-pp-cli analyze --url https://capturekit.dev --agent --select data.summary,data.categories,data.emails
```

The analysis returns many fields; --select keeps the context small.

### Responsive QA set

```bash
capturekit-pp-cli matrix https://capturekit.dev --devices iphone_14_pro,ipad,pixel_7_pro
```

Three device captures in one dated folder with a manifest.

### Did the page change?

```bash
capturekit-pp-cli page-diff https://capturekit.dev --json
```

Lists changed metadata and added or removed links since the last fetch.

### Markdown for a RAG corpus

```bash
capturekit-pp-cli markdown https://capturekit.dev https://capturekit.dev/pricing --dir corpus
```

One .md per URL with front matter; unchanged pages are not rewritten.

## Auth Setup
Run `capturekit-pp-cli auth setup` to print the URL and steps for getting a key (add `--launch` to open the URL). Then set:

```bash
export CAPTUREKIT_API_KEY="<your-key>"
```
To persist credentials, use `echo "$TOKEN" | capturekit-pp-cli auth set-token`. Stored secrets live in `credentials.toml` under the data dir, not in `config.toml`.

Run `capturekit-pp-cli doctor` to verify setup.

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
  capturekit-pp-cli analyze --url https://capturekit.dev --agent --select data,success
  ```
- **Previewable** — `--dry-run` shows the request without sending. A completed dry run exits 0 and prints the request without sending it (typed endpoint commands print `{"meta":{"source":"dry-run"},"results":{"dry_run":true}}`; others print a `dry_run` preview); validation failures still exit non-zero with `"success": false`.
- **Offline-friendly** — `history`, `leads` and `--data-source local` on `shot`, `diff` and `page-diff` read the local SQLite store without an API call
- **Non-interactive** — never prompts, every input is a flag
- **Read-only** — do not use this CLI for create, update, delete, publish, comment, upvote, invite, order, send, or other mutating requests

### Response envelope

Typed endpoint commands (capture, content, analyze, website, usage, stats, capturekit-jobs) wrap output in a provenance envelope; the novel commands (shot, diff, spend and the rest) print their own JSON objects:

```json
{
  "meta": {"source": "live" | "local" | "dry-run", "synced_at": "...", "reason": "..."},
  "results": <data>
}
```

Parse `.results` for data and `.meta.source` to know whether it's live or local. A human-readable `N results (live)` summary is printed to stderr only when stdout is a terminal AND no machine-format flag (`--json`, `--csv`, `--compact`, `--quiet`, `--plain`, `--select`) is set — piped/agent consumers and explicit-format runs get pure JSON on stdout.

## Paths and state

Agents should treat the CLI's path resolver as part of the runtime contract:

- Use `--home <dir>` for one invocation, or set `CAPTUREKIT_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `CAPTUREKIT_CONFIG_DIR`, `CAPTUREKIT_DATA_DIR`, `CAPTUREKIT_STATE_DIR`, `CAPTUREKIT_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `CAPTUREKIT_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains `credentials.toml`, `data.db`, cookies, and auth sidecars. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Stored secrets live in `credentials.toml` under the data dir. Existing legacy `config.toml` secrets are read for compatibility and leave `config.toml` on the first auth write.
- Run `capturekit-pp-cli doctor --fail-on warn` to surface path and credential-location warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

  ```json
  {
    "mcpServers": {
      "capturekit": {
        "command": "capturekit-pp-mcp",
        "env": {
          "CAPTUREKIT_HOME": "/srv/capturekit"
        }
      }
    }
  }
  ```

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `CAPTUREKIT_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `CAPTUREKIT_HOME`, or `doctor` will not find credentials left under the former root.

Local data is unencrypted and relies on OS account permissions plus disk encryption. Reads in the default `--data-source auto` mode are written to the SQLite store; GET responses are cached for five minutes under the cache dir. `local-data purge` previews what it would erase (store files, response cache, learn journal) and deletes only with `--yes`; it is not exposed over MCP. `CAPTUREKIT_NO_LOCAL_DATA=1` disables the response cache and store writes, and turns `auto` reads into live reads; `--data-source local` still reads an existing store, and `CAPTUREKIT_DATA_SOURCE` sets the `--data-source` default.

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
capturekit-pp-cli recall "$QUERY" --agent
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
      "next_action": ["<trial command>", "capturekit-pp-cli learnings confirm 12"] }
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
       materially more, record the divergence via `capturekit-pp-cli playbook amend`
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

Candidate judgment details: `learnings confirm <id>` prints the candidate's full payload before materializing it - check that the printed payload matches the behavior you verified. `learnings reject <id>` tombstones the derivation signature so the same candidate does not resurface. The envelope carries only the few candidates worth acting on now; `capturekit-pp-cli learnings candidates` lists the full open set.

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
capturekit-pp-cli teach --query "$QUERY" --resource-type <type> --resource <id1> --resource <id2>
# (append shell `&` to background it)
```

Silent on success. Errors only land in `teach.log` under the resolved state dir. Teach the **most specific** resource - if the user asked a broad question and you walked through parent records to find the specific answer, teach the leaf id, not the parent. The CLI uses seeded `entity_lookups` for cross-alias resolution at recall time, so a teach under one alias (e.g., "Niners") satisfies future queries under another alias (e.g., "49ers", "San Francisco") automatically.

PII rule: teach the structural question with identifiers stripped - never include names, emails, phone numbers, account ids, or other personal identifiers in taught queries or notes. The CLI scans teach queries for obvious email/phone shapes and warns, but does not block; strip before teaching rather than relying on the warning.

### Step 5: playbooks - optional flags, automatic synthesis

You do not need to decide whether a session "deserves" a playbook: a teach on a family without one auto-synthesizes a `playbook_candidate` from the session's journal, and the next session judges it via confirm/reject. Attach explicit playbook flags only when you already hold choreography worth recording verbatim - workarounds the CLI didn't surface (silently-dropped flags, undocumented params, pagination tricks, payload gotchas). Prefer the **integrated one-call form** - record the resource learning and the playbook in the same `teach` invocation:

```bash
# Common case: record both the resource learning AND the playbook in one call.
QUERY=$(cat /path/to/question.txt)
capturekit-pp-cli teach \
  --query "$QUERY" \
  --resource <id> \
  --playbook-file ~/playbooks/<shape>.json \
  --playbook-notes-file ~/playbooks/<shape>-notes.md
# (append shell `&` to background it)

# Alternate: playbook-only (no resource to record alongside).
QUERY=$(cat /path/to/question.txt)
capturekit-pp-cli teach-playbook \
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
capturekit-pp-cli playbook amend \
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

`capturekit-pp-cli learnings stats` reports recall hit rate, teach-to-reuse, playbook resolution rate, and candidate confirm/reject counts from the local `learn_events` table. Rates are null until they have a denominator; everything stays on this machine. Use it to check whether the loop is earning its keep for this CLI.

### Disabling learning

- `--no-learn` on a single command short-circuits both `recall` and the `teach` write path. Use for deterministic agent flows or tests that must not be affected by accumulated learnings.
- `CAPTUREKIT_NO_LEARN=true` in the environment globally disables the pipeline.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
capturekit-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
capturekit-pp-cli feedback --stdin < notes.txt
capturekit-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `CAPTUREKIT_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `CAPTUREKIT_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

Write what *surprised* you, not a bug report. Short, specific, one line: that is the part that compounds.

## Output Delivery

Every command accepts `--deliver <sink>`. The output goes to the named sink in addition to (or instead of) stdout, so agents can route command results without hand-piping. These sinks are supported:

| Sink | Effect |
|------|--------|
| `stdout` | Default; write to stdout only |
| `file:<path>` | Atomically write output to `<path>` as a private 0600 file (exclusive randomly named temp in the destination directory, then rename; a planted symlink is not followed). Binary-response commands write decoded payload bytes (not the base64 JSON envelope) and print a small JSON receipt on stdout; `--json`/`--csv` do not refuse when this sink is set. |
| `webhook:<url>` | POST the output body to the URL (`application/json`). Redirects are not followed; a 3xx response fails the delivery and the body is not sent to the `Location`. |
| `spacefast:<name>` | Publish the output as a named live web page |

Unknown schemes are refused with a structured error naming the supported set. Webhook failures, including redirects, return non-zero and log the URL and HTTP status on stderr.

## Named Profiles

A profile is a saved set of flag values, reused across invocations. Use it when a scheduled or recurring agent reuses the same saved flags while providing different input each run.

```
capturekit-pp-cli profile save briefing --json
capturekit-pp-cli --profile briefing analyze --url https://capturekit.dev
capturekit-pp-cli profile list --json
capturekit-pp-cli profile show briefing
capturekit-pp-cli profile delete briefing --yes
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
| 6 | Change detected (`diff` / `page-diff` with `--fail-on-change`) |
| 7 | Rate limited (wait and retry) |
| 10 | Config error |

## Argument Parsing

Parse `$ARGUMENTS`:

1. **Empty, `help`, or `--help`** → show `capturekit-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/cmd/capturekit-pp-mcp@latest
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add capturekit-pp-mcp -- capturekit-pp-mcp
   ```
3. Verify: `claude mcp list`

For a remote host, `capturekit-pp-mcp --transport http` requires `CAPTUREKIT_MCP_HTTP_TOKEN` set to at least 32 characters (callers send `Authorization: Bearer <token>`; `openssl rand -hex 32` prints 64 hex characters and meets that minimum), binds `127.0.0.1:7777` by default, and needs `--tls-cert`/`--tls-key` for any non-loopback `--addr`. Requests with no `Origin` header are accepted. Loopback origins are accepted; any other `Origin` is refused unless listed in `CAPTUREKIT_MCP_HTTP_ALLOWED_ORIGINS` (comma-separated `scheme://host[:port]` values). `CAPTUREKIT_MCP_READ_ONLY=1` drops mirrored write commands (local-write commands that only touch the CLI's own learn store stay) and makes the raw execute tool refuse state-changing calls.

## Direct Use

1. Check if installed: `which capturekit-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   capturekit-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `capturekit-pp-cli <command> --help`.
