---
name: pp-chartquery
description: "Charts, diagrams, QR codes, barcodes and thermal labels from the terminal, plus CSV-to-chart, incremental diagram builds, free share re-renders and printer-file lint that never pay twice for the same image. Trigger phrases: `make a chart from this CSV`, `render this mermaid diagram`, `generate a QR code`, `make a barcode for this SKU`, `validate this ZPL label`, `use chartquery`, `run chartquery`."
author: "Josselin"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - chartquery-pp-cli
    install:
      - kind: go
        bins: [chartquery-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/cmd/chartquery-pp-cli
---

# ChartQuery — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `chartquery-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install chartquery --cli-only
   ```
2. Verify: `chartquery-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/cmd/chartquery-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Every ChartQuery endpoint is a command; image renderers write PNG, SVG or PDF to a file with --deliver file:<path>. On top: plot turns a CSV into a chart, build renders a docs folder of mermaid/d2/plantuml/graphviz sources incrementally, refill updates a shared chart for free, shares tracks link expiry, spend explains credit use, and label lint checks printer files before a print run.

## When to Use This CLI

Use this CLI when an agent or a script needs an image from data or source: a chart from a CSV or a Chart.js config, a diagram from mermaid/d2/plantuml/graphviz source, a styled QR code or barcode, or a thermal label preview. It also validates, parses, converts and compiles TSC/ZPL/EPL printer commands, tracks shared links and their expiry, and accounts for credits.

## Anti-triggers

Do not use this CLI for:
- Interactive dashboards or BI exploration over a live database
- Editing images or photos
- Sending labels to a physical printer (the CLI produces printer commands, it does not print)
- Decoding or scanning existing QR codes or barcodes

## Unique Capabilities

### Data and sources to images
- **`plot`** — Turn a CSV or JSON file into a bar, line, pie or other chart image in one command, without writing a Chart.js config.

  _Reach for it when an agent has tabular data and needs a picture of it, not a hand-built chart config._

  ```bash
  chartquery-pp-cli plot --labels Jan,Feb,Mar --data 12,15,9 --type bar --json
  ```
- **`build`** — Render every mermaid, d2, plantuml and graphviz source in a docs folder to SVG or PNG next to it, re-rendering only the files that changed.

  _Use it in docs-as-code repos and CI instead of installing mermaid-cli, a JVM for PlantUML and the d2 binary._

  ```bash
  chartquery-pp-cli build --source 'graph TD; Start-->Review-->Done' --engine mermaid --json
  ```

### Shares and credits
- **`refill`** — Update a shared chart with new labels, first-series data, title or size for free, through its public render link.

  _Use it for recurring reports: the first render costs credits, updates within three days cost nothing._

  ```bash
  chartquery-pp-cli refill latest --labels Mon,Tue,Wed --data 3,5,8 --json
  ```
- **`shares`** — See every chart, diagram, QR code, barcode or label shared through this CLI, its links, and when each one expires.

  _Use it before posting or re-posting a link, to know whether it is still alive._

  ```bash
  chartquery-pp-cli shares --expiring 24h --json
  ```
- **`spend`** — Credits this CLI spent per endpoint, day, kind or command, credits saved by reuse, and the balance left in the current period.

  _Use it to explain a credit burn or to check room before a large build or batch._

  ```bash
  chartquery-pp-cli spend --since 7d --json
  ```

### Label printing
- **`label lint`** — Validate and summarize a set of ZPL, TSC or EPL printer files in one pass, with a non-zero exit when any file has errors.

  _Use it before a print run or in CI so a broken label template never reaches a printer._

  ```bash
  chartquery-pp-cli label lint --source '^XA^FO10,10^A0N,20,20^FDHello^FS^XZ' --language zpl --json
  ```

## Command Reference

**barcode** — Manage barcode

- `chartquery-pp-cli barcode` — Generate a barcode. POST data. Default type is code128.

**chart** — Manage chart

- `chartquery-pp-cli chart ai` — Generate a chart from a prompt. POST prompt (5-1000 chars). Optional raw_data and title.
- `chartquery-pp-cli chart create` — Render a Chart.js image. POST type and data with datasets. Do not wrap the config in query.
- `chartquery-pp-cli chart render` — Render a previously saved chart by ID. Public, no API key required. Supports URL overrides for templates (?data1=, ?labels=, ?title=…).
- `chartquery-pp-cli chart view` — View a previously saved chart as an interactive HTML page. Public, no API key required. Iframe-embeddable.

**chartquery-jobs** — Manage chartquery jobs

- `chartquery-pp-cli chartquery-jobs <id>` — Poll the status, progress (0–100) and result of a job started with `is_async=true`. Polling is free.

**diagram** — Manage diagram

- `chartquery-pp-cli diagram ai` — Generate a diagram from a prompt. POST prompt (5-1000 chars). Optional diagram_type (mermaid, d2, plantuml, graphviz).
- `chartquery-pp-cli diagram create` — Render a diagram. POST diagram_type and diagram_source. Do not send type, query, or format.
- `chartquery-pp-cli diagram render` — Render a previously saved diagram by ID. Public, no API key required. Supports ?format= and ?query= overrides.
- `chartquery-pp-cli diagram view` — View a previously saved diagram as an HTML page. Public, no API key required.

**label** — Manage label

- `chartquery-pp-cli label lint` — Validate and summarize a set of ZPL, TSC or EPL printer files in one pass; exit 6 when any file has errors.
- `chartquery-pp-cli label compile` — Compile a label to printer commands (tsc, zpl, epl, …). POST width, language, and elements.
- `chartquery-pp-cli label convert` — Convert printer commands from one language to another. POST source, from, and to.
- `chartquery-pp-cli label parse` — Parse printer commands into structured elements. POST source and language (tsc, zpl, epl, …).
- `chartquery-pp-cli label preview` — Preview a thermal label. POST a JSON object with width and elements. Do not send query.
- `chartquery-pp-cli label render` — Render a previously saved label by ID. Public, no API key required. Supports ?format= override.
- `chartquery-pp-cli label validate` — Validate printer commands. POST source (the raw commands) and language (tsc, zpl, epl, …).
- `chartquery-pp-cli label view` — View a previously saved label as an HTML page. Public, no API key required. Iframe-embeddable with inline SVG rendering.

**qrcode** — Manage qrcode

- `chartquery-pp-cli qrcode` — Generate a QR code. POST data (URL, text, vCard, WiFi).

**stats** — Manage stats

- `chartquery-pp-cli stats` — Infrastructure health for an engine or endpoint over the last hour. Not scoped to your account or tenant.

**usage** — Manage usage

- `chartquery-pp-cli usage` — Return this account's ChartQuery usage and credit balance. No body. Requires an API key.


**Workflow commands**

- `chartquery-pp-cli plot [file]` — CSV/JSON file or inline values to a chart image (`-o`); identical renders are reused for 0 credits.
- `chartquery-pp-cli build [dir|file|-]` — Render mermaid, d2, plantuml, graphviz and dbml sources next to themselves; only changed sources are re-rendered.
- `chartquery-pp-cli refill [share-id|latest]` — Re-render a chart share through its public render link with new labels, first-series data, title or size; no key, no credits.
- `chartquery-pp-cli shares` — List the shares this CLI recorded and their expiry (local store only).
- `chartquery-pp-cli spend` — Credits from the local ledger, grouped by endpoint, day, kind or command, plus the live balance.
- `chartquery-pp-cli batch [kind] [values...]` — Render many QR codes, barcodes, charts, diagrams or labels into a folder with a manifest, a credit budget and resume.
- `chartquery-pp-cli wait [job-id]` — Block until an `--is-async` job finishes, then print it.
- `chartquery-pp-cli request [path]` — Call any ChartQuery API path (GET or POST); image answers go to `-o`.

## Images, files and share links

- Generated renderers (`chart create`, `chart ai`, `chart render`, `diagram create`, `diagram ai`, `diagram render`, `qrcode`, `barcode`, `label preview`, `label render`) write the image with `--deliver file:<path>`. `plot`, `build`, `refill` and `request` take `-o/--output`.
- Do not combine `--json`, `--select` or `--agent` with a generated renderer that returns an image: it exits 2 with "binary response cannot be rendered as structured output". Use `--deliver file:<path>` instead.
- `--share` returns view, render and embed links instead of an image; shares last 3 days and are recorded for `shares` and `refill`. Known limitation: a generated renderer run with `--share --json` still exits with "binary response cannot be rendered as structured output". Run it without `--json` (the share JSON is printed as is), or use `plot --share --json` for charts.
- `chart render`, `chart view`, `diagram render`, `diagram view`, `label render`, `label view` and `refill` use public links by id and need no API key.
- `diagram ai` is a POST call with a prompt; the GET form of `/v1/diagram/ai` is not exposed.
- The local store is filled only by this CLI's own calls: the credit ledger, stored renders, shares and build state. There is no sync command.

### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
chartquery-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching runnable command. Curated features and promoted commands keep their descriptions as ranking boosts, and an exact command path or name outranks a fuzzy match. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Recipes

### Monthly revenue chart from a CSV

```bash
chartquery-pp-cli plot sales.csv --type line --x month --y revenue,cost --title 'Revenue 2026' -o revenue.png
```

Columns become datasets; the same file and options a second time are served from the local store for 0 credits.

### Rebuild only the changed diagrams

```bash
chartquery-pp-cli build docs --format svg
```

Each .mmd, .d2, .puml or .dot file is rendered next to itself only when its source changed since the last build.

### Update a shared chart for free

```bash
chartquery-pp-cli refill cq-a1b2c3d4-e5f6-7890-abcd-ef1234567890 --labels Mon,Tue,Wed --data 12,15,9 -o today.png
```

Uses the public render link of a chart shared in the last three days; no key and no credits.

### Credits left, narrowed

```bash
chartquery-pp-cli usage --agent --select credits.remaining,credits.consumed,period.end
```

The usage answer carries account, key and quota blocks; --select keeps only the credit numbers.

### Lint label files before printing

```bash
chartquery-pp-cli label lint shipping.zpl returns.zpl --language zpl --json
```

Validate and parse each file; the exit code is non-zero when any file has an error.

## Auth Setup
ChartQuery uses an API key sent in the `x-api-key` header; there is no browser login. Run `chartquery-pp-cli auth setup` to print the URL and steps for getting a key (add `--launch` to open the URL). Then set:

```bash
export CHARTQUERY_API_KEY="<your-key>"
```
To persist credentials, use `echo "$TOKEN" | chartquery-pp-cli auth set-token`. Stored secrets live in `credentials.toml` under the data dir, not in `config.toml`.

Run `chartquery-pp-cli auth status` or `chartquery-pp-cli doctor` to verify setup. Public render/view commands and `refill` work without a key.

## Agent Mode

Add `--agent` to any command. Expands to: `--json --compact --no-input --no-color`.

Global format flags share one contract on promoted, novel, and `--deliver` paths:

- `--json` — one JSON document on stdout (not for image answers; see Images, files and share links)
- `--compact` — keep identity/status/timestamp fields; does not change the document vs stream shape
- `--csv` / `--plain` — tabular rows (collection envelopes unwrap to the row array). `--csv` prefixes `'` on a cell or header key that starts with `=`, `+`, `-`, `@`, tab, CR, or LF (fullwidth `＝＋－＠` too) so a spreadsheet does not run it as a formula; a plain signed number such as `-5` or `+2.5e3` is unchanged.
- `--quiet` — one identity value per row, no envelope

- **Pipeable** — JSON on stdout, errors on stderr
- **Filterable** — `--select` keeps a subset of fields. Dotted paths descend into nested structures; arrays traverse element-wise. Critical for keeping context small on verbose APIs:

  ```bash
  chartquery-pp-cli usage --agent --select credits.remaining,period.end
  ```
- **Previewable** — `--dry-run` shows the request without sending. A completed dry run exits 0 with `"success": true` and `"dry_run": true` and no HTTP `status`; validation failures still exit non-zero with `"success": false`.
- **Non-interactive** — never prompts, every input is a flag
- **Writes** — render commands spend credits and write image files; `--share` publishes a public link for 3 days. The CLI cannot update or delete anything on ChartQuery. Check cost with `--dry-run` first

## Paths and state

Agents should treat the CLI's path resolver as part of the runtime contract:

- Use `--home <dir>` for one invocation, or set `CHARTQUERY_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `CHARTQUERY_CONFIG_DIR`, `CHARTQUERY_DATA_DIR`, `CHARTQUERY_STATE_DIR`, `CHARTQUERY_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `CHARTQUERY_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains `credentials.toml` and `data.db` (credit ledger, stored renders, shares, build state). `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Stored secrets live in `credentials.toml` under the data dir. Existing legacy `config.toml` secrets are read for compatibility and leave `config.toml` on the first auth write.
- Run `chartquery-pp-cli doctor --fail-on warn` to surface path and credential-location warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

  ```json
  {
    "mcpServers": {
      "chartquery": {
        "command": "chartquery-pp-mcp",
        "env": {
          "CHARTQUERY_HOME": "/srv/chartquery"
        }
      }
    }
  }
  ```

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `CHARTQUERY_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `CHARTQUERY_HOME`, or `doctor` will not find credentials left under the former root.

Local data is unencrypted and relies on OS account permissions plus disk encryption. GET responses are cached for five minutes under the cache dir. `local-data purge` previews what it would erase (store files, response cache, learn journal) and deletes only with `--yes`; it is not exposed over MCP. `CHARTQUERY_NO_LOCAL_DATA=1` disables the response cache and store writes, and turns `auto` reads into live reads.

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
chartquery-pp-cli recall "$QUERY" --agent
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
      "next_action": ["<trial command>", "chartquery-pp-cli learnings confirm 12"] }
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
       materially more, record the divergence via `chartquery-pp-cli playbook amend`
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

Candidate judgment details: `learnings confirm <id>` prints the candidate's full payload before materializing it - check that the printed payload matches the behavior you verified. `learnings reject <id>` tombstones the derivation signature so the same candidate does not resurface. The envelope carries only the few candidates worth acting on now; `chartquery-pp-cli learnings candidates` lists the full open set.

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
chartquery-pp-cli teach --query "$QUERY" --resource-type <type> --resource <id1> --resource <id2>
# (append shell `&` to background it)
```

Silent on success. Errors only land in `teach.log` under the resolved state dir. Teach the **most specific** resource - if the user asked a broad question and you walked through parent records to find the specific answer, teach the leaf id, not the parent. The CLI uses seeded `entity_lookups` for cross-alias resolution at recall time, so a teach under one alias (e.g., "Niners") satisfies future queries under another alias (e.g., "49ers", "San Francisco") automatically.

PII rule: teach the structural question with identifiers stripped - never include names, emails, phone numbers, account ids, or other personal identifiers in taught queries or notes. The CLI scans teach queries for obvious email/phone shapes and warns, but does not block; strip before teaching rather than relying on the warning.

### Step 5: playbooks - optional flags, automatic synthesis

You do not need to decide whether a session "deserves" a playbook: a teach on a family without one auto-synthesizes a `playbook_candidate` from the session's journal, and the next session judges it via confirm/reject. Attach explicit playbook flags only when you already hold choreography worth recording verbatim - workarounds the CLI didn't surface (silently-dropped flags, undocumented params, pagination tricks, payload gotchas). Prefer the **integrated one-call form** - record the resource learning and the playbook in the same `teach` invocation:

```bash
# Common case: record both the resource learning AND the playbook in one call.
QUERY=$(cat /path/to/question.txt)
chartquery-pp-cli teach \
  --query "$QUERY" \
  --resource <id> \
  --playbook-file ~/playbooks/<shape>.json \
  --playbook-notes-file ~/playbooks/<shape>-notes.md
# (append shell `&` to background it)

# Alternate: playbook-only (no resource to record alongside).
QUERY=$(cat /path/to/question.txt)
chartquery-pp-cli teach-playbook \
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
chartquery-pp-cli playbook amend \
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

`chartquery-pp-cli learnings stats` reports recall hit rate, teach-to-reuse, playbook resolution rate, and candidate confirm/reject counts from the local `learn_events` table. Rates are null until they have a denominator; everything stays on this machine. Use it to check whether the loop is earning its keep for this CLI.

### Disabling learning

- `--no-learn` on a single command short-circuits both `recall` and the `teach` write path. Use for deterministic agent flows or tests that must not be affected by accumulated learnings.
- `CHARTQUERY_NO_LEARN=true` in the environment globally disables the pipeline.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
chartquery-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
chartquery-pp-cli feedback --stdin < notes.txt
chartquery-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `CHARTQUERY_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `CHARTQUERY_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

Write what *surprised* you, not a bug report. Short, specific, one line: that is the part that compounds.

## Output Delivery

Every command accepts `--deliver <sink>`. The output goes to the named sink in addition to (or instead of) stdout, so agents can route command results without hand-piping. Four sinks are supported:

| Sink | Effect |
|------|--------|
| `stdout` | Default; write to stdout only |
| `file:<path>` | Atomically write output to `<path>` as a private 0600 file (exclusive randomly named temp in the destination directory, then rename; a planted symlink is not followed). Binary-response commands write decoded payload bytes (not the base64 JSON envelope) and print a small JSON receipt on stdout; `--json`/`--csv` do not refuse when this sink is set. |
| `webhook:<url>` | POST the output body to the URL (`application/json`). Redirects are not followed; a 3xx response fails the delivery and the body is not sent to the `Location`. |
| `spacefast:<name>` | Publish the output as a live web page on Spacefast (an external service; `SPACEFAST_TOKEN` selects an account). |

Unknown schemes are refused with a structured error naming the supported set. Webhook failures, including redirects, return non-zero and log the URL and HTTP status on stderr.

## Named Profiles

A profile is a saved set of flag values, reused across invocations. Use it when a scheduled or recurring agent reuses the same saved flags while providing different input each run.

```
chartquery-pp-cli profile save briefing --json
chartquery-pp-cli --profile briefing qrcode --data https://www.chartquery.com --deliver file:qr.png
chartquery-pp-cli profile list --json
chartquery-pp-cli profile show briefing
chartquery-pp-cli profile delete briefing --yes
```

Explicit flags always win over profile values; profile values win over defaults. `agent-context` lists all available profiles under `available_profiles` so introspecting agents discover them at runtime.

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 2 | Usage error (wrong arguments) |
| 3 | Resource not found |
| 4 | Authentication required |
| 5 | API error (upstream issue); also any failed item in `build` or `batch` |
| 6 | Invalid input: `label lint` found a file with errors |
| 7 | Rate limited (wait and retry) |
| 10 | Config error |

## Argument Parsing

Parse `$ARGUMENTS`:

1. **Empty, `help`, or `--help`** → show `chartquery-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/cmd/chartquery-pp-mcp@latest
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add chartquery-pp-mcp -- chartquery-pp-mcp
   ```
3. Verify: `claude mcp list`

For a remote host, `chartquery-pp-mcp --transport http` requires `CHARTQUERY_MCP_HTTP_TOKEN` set to at least 32 characters (callers send `Authorization: Bearer <token>`; `openssl rand -hex 32` prints 64 hex characters and meets that minimum), binds `127.0.0.1:7777` by default, and needs `--tls-cert`/`--tls-key` for any non-loopback `--addr`. Requests with no `Origin` header are accepted. Loopback origins are accepted; any other `Origin` is refused unless listed in `CHARTQUERY_MCP_HTTP_ALLOWED_ORIGINS` (comma-separated `scheme://host[:port]` values). `CHARTQUERY_MCP_READ_ONLY=1` drops mirrored write commands (local-write commands that only touch the CLI's own learn store stay) and makes the raw execute tool refuse state-changing calls.

## Direct Use

1. Check if installed: `which chartquery-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   chartquery-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `chartquery-pp-cli <command> --help`.
