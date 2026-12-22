# Google Flow CLI

**Your Flow projects, media and credits from the terminal, with no browser: plus charge audits, batch cost checks and lockout pacing Flow itself never shows.**

Reads Flow over the same batchexecute calls the web app makes, using your own Google cookies, and mirrors projects and media into a local SQLite store. On top: `reconcile` compares recorded balance snapshots to say whether failed generations were charged, `queue estimate` prices a batch before you spend, and `pace` estimates how close you are to an 'unusual activity' lockout. It never submits generations: `queue handoff` hands a prepared queue to Flow in your browser.

Learn more at [Google Flow](https://flow.google.com).

Created by [@wryenmeek](https://github.com/wryenmeek) (github-actionsbot).
Contributors: [@edunascimentt](https://github.com/edunascimentt) (João Eduardo).

## Install

The recommended path installs both the `flow-pp-cli` binary and the `pp-flow` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install flow
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install flow --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install flow --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install flow --agent claude-code
npx -y @mvanhorn/printing-press-library install flow --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.12 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/cmd/flow-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/flow-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install flow --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-flow --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-flow --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install flow --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

The bundle reuses your local browser session — set it up first if you haven't:

```bash
flow-pp-cli auth login --browser
```

On macOS that reads Chrome, Brave, Edge, Arc or Chromium (`--browser brave` picks one). On another browser or system, export the flow.google.com cookies to a Playwright storage-state JSON or a raw Cookie header file and run `flow-pp-cli auth login --cookies-file <path>` instead.

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/flow-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/cmd/flow-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "flow": {
      "command": "flow-pp-mcp"
    }
  }
}
```

</details>

## Authentication

Flow has no official API; this CLI uses your Google session cookies. Run `flow-pp-cli auth login --browser` to read them from your browser. On macOS it reads Chrome, Brave, Edge, Arc and Chromium directly (it asks the Keychain for the browser's Safe Storage key) and picks the signed-in profile; `--browser brave` names one browser and `--profile` picks a profile by folder or display name. Elsewhere, or as a fallback, it reads Chrome through pycookiecheat, cookies, or cookie-scoop-cli; `--chrome` is short for `--browser chrome`. For any other browser, export the flow.google.com cookies as a Playwright storage-state JSON or a raw Cookie header file and run `flow-pp-cli auth login --cookies-file <path>`; cookie-editor JSON arrays and Netscape cookies.txt files are not parsed. Or set FLOW_COOKIES to the Cookie header. The `auth status` subcommand shows where the cookies come from (it exits 4 when none are set), and `auth logout` clears stored cookies. Each run scrapes the page's CSRF token itself. Generating media needs a reCAPTCHA token only Flow's page can mint, so the CLI never submits generations: `queue handoff` prints the queue and, with `--open`, opens Flow in your browser.

## Quick Start

```bash
# Checks config and auth wiring without touching the network
flow-pp-cli doctor --dry-run

# See today's balance and what it buys on each model
flow-pp-cli credits runway

# Mirror projects and media into the local store
flow-pp-cli sync

# Wait on anything still generating
flow-pp-cli watch --stale 30m --timeout 20m

```

## Unique Features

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

## Usage

Run `flow-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `FLOW_CONFIG_DIR`, `FLOW_DATA_DIR`, `FLOW_STATE_DIR`, or `FLOW_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `FLOW_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export FLOW_HOME=/srv/flow
flow-pp-cli doctor
```

Under `FLOW_HOME=/srv/flow`, the four dirs resolve to `/srv/flow/config`, `/srv/flow/data`, `/srv/flow/state`, and `/srv/flow/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:FLOW_HOME = "C:\srv\flow"
flow-pp-cli doctor
```

Under `$env:FLOW_HOME = "C:\srv\flow"`, the four dirs resolve to `C:\srv\flow\config`, `C:\srv\flow\data`, `C:\srv\flow\state`, and `C:\srv\flow\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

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

Precedence matters in fleets: an ambient per-kind variable such as `FLOW_DATA_DIR` overrides an explicit `--home` for that kind. Use `FLOW_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `FLOW_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `flow-pp-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `flow-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `flow-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `FLOW_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `FLOW_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### credits

Flow credit balance and daily allowance

- **`flow-pp-cli credits`** - Show remaining credits, daily allowance and next refresh (rpcid nzlxg)

### media

Images, videos and queue records inside a project

- **`flow-pp-cli media get`** - Status and signed download URL of one generation by workflow id (rpcid as29s)
- **`flow-pp-cli media list`** - List a project's media and in-flight generations (rpcid Zzl0ze)
- **`flow-pp-cli media restore`** - Restore media from Trash (rpcid pGCYOe; no credits)
- **`flow-pp-cli media trash`** - Move media to Trash (rpcid pGCYOe; no credits)

### models

Model catalog and your plan's entitlements

- **`flow-pp-cli models entitlements`** - Models and features enabled for your account (rpcid yBhWQ)
- **`flow-pp-cli models list`** - List image/video/audio models with retirement dates (rpcid HTrJv)

### projects

Flow projects

- **`flow-pp-cli projects create`** - Create an empty project (rpcid jHPbke; no credits, not idempotent)
- **`flow-pp-cli projects get`** - Show one project (rpcid ngNC2)
- **`flow-pp-cli projects list`** - List your Flow projects, newest first (rpcid UpteDb)

### sessions

Flow agent chat sessions of a project

- **`flow-pp-cli sessions <project_id>`** - List agent sessions in a project (rpcid mrlkwd)

### styles

Style presets

- **`flow-pp-cli styles`** - List style presets (rpcid orwuxb)

### tools

Flow Tools (quick-flow templates)

- **`flow-pp-cli tools`** - List Flow Tools (rpcid tRARke)


### credits


- **`flow-pp-cli credits runway`** - See how many seconds or clips your balance buys on each model you can use and how much is at risk at the next refresh; prices assume the top tier unless --tier is set.


### pace


- **`flow-pp-cli pace`** - Estimate how close you are to Flow's 'unusual activity' lockout and the earliest safe next submit, from the submits this CLI has recorded.


### queue


- **`flow-pp-cli queue estimate`** - Price a prepared batch (queue file) against your live balance and catch retired models, plan gaps and bad durations before spending; prices assume the top tier unless --tier is set.

- **`flow-pp-cli queue collect`** - After submitting a queue in the browser, attach each produced clip to its queue item and list items that never produced anything.


### reconcile


- **`flow-pp-cli reconcile`** - See which failed or stuck generations may have cost you credits, with a charged yes/no/maybe verdict backed by recorded balance snapshots (maybe when there are none).


### spend


- **`flow-pp-cli spend`** - Estimated credits by project, model or week from synced media, priced at current catalog prices, with failed attempts and re-rolls broken out.


### watch


- **`flow-pp-cli watch`** - Wait on every running generation at once and see which finish, fail, or stay in flight longer than --stale (flagged as stuck).

### auth

- **`flow-pp-cli auth login`** - Store Flow session cookies: `--browser [chrome|brave|edge|arc|chromium]` reads the browser (on macOS all five, natively), `--cookies-file <path>` imports a Playwright storage-state JSON or raw Cookie header file
- **`flow-pp-cli auth status`** - Show whether cookies are configured and where they come from
- **`flow-pp-cli auth logout`** - Clear stored cookies

### media download

- **`flow-pp-cli media download`** - Download finished images and videos to `<out>/<project>/<workflow_id>.<ext>`; bulk with `--all` (after `sync`) or `--project`, resumable

### queue add / handoff

- **`flow-pp-cli queue add`** - Append planned generations to a local queue file (created if missing); no network call
- **`flow-pp-cli queue handoff`** - Print pending items in submit order, mark them handed off, and with `--open` open the project in your browser; submits nothing. It warns about items the cached model catalog rejects; `--strict` refuses to hand off when any item fails that check

### Generation and known limits

- This CLI never submits a generation. Flow requires a single-use reCAPTCHA token that only its own page mints, so the path is `queue add` → `queue estimate` → `queue handoff --open` (you submit in the browser) → `watch` → `queue collect`.
- Your plan tier is not readable, so `credits runway`, `queue estimate`, `spend`, and `reconcile` price every model at the most expensive tier it is offered on unless you pass `--tier 1|2|3`.
- `reconcile` verdicts rely on balance snapshots that this CLI records on every balance read (`credits`, `credits runway`, `queue estimate`). Without a snapshot before and after a generation, the verdict is `maybe`.
- Live reads are cached locally for `reconcile`, `pace` and `spend`: every successful balance, project, media-listing and status read (including `--data-source live` and read-only MCP calls) records a credit snapshot or media row in the local store (or the `--db` file `sync` was given); with `FLOW_NO_LOCAL_DATA=1` nothing is recorded and no store is created. Signed media URLs are never stored: the first time this version opens a store it removes any an older version saved, from the rows and the search index. A `reconcile` "yes, charged" also needs every stored project's media listed (`sync`) after the balance snapshot that follows the generation; otherwise the verdict is `maybe` and says how many projects are stale (`sync --max-projects` must cover them all).
- `pace` and `spend` see only what the local store recorded; run `sync` first when you generated from elsewhere. `spend` uses current catalog prices, so its numbers are estimates.
- `media download` saves each file in the format Flow serves it (usually MP4, JPG or PNG). It has no GIF export and no upscale.
- `auth login --browser` reads Chrome, Brave, Edge, Arc and Chromium directly on macOS only. On other systems it reads Chrome through a cookie tool; for any other browser there, export the cookies to a file and use `--cookies-file`.





### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`flow-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`flow-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`flow-pp-cli learnings list`** - Inspect taught rows
- **`flow-pp-cli learnings forget <query>`** - Undo a teach
- **`flow-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`flow-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`flow-pp-cli teach-pattern`** - Install a query/resource template up front
- **`flow-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `FLOW_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `flow-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
flow-pp-cli credits

# JSON for scripting and agents
flow-pp-cli credits --json
# Filter to specific fields
flow-pp-cli credits --json --select balance,refresh_at

# Dry run — show the request without sending
flow-pp-cli credits --dry-run

# Agent mode — JSON + compact + no prompts in one flag
flow-pp-cli credits --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit retries** - add `--idempotent` to create retries when a no-op success is acceptable
- **Explicit confirmation** - `--agent` does not imply `--yes`; pass `--yes` separately only after the target, arguments, and side effects are clear
- **Piped input** - write commands can accept structured input when their help lists `--stdin`
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `6` partial failure, `7` rate limited, `10` config error.

## Freshness

This CLI owns bounded freshness for registered store-backed read command paths. In `--data-source auto` mode, covered commands check the local SQLite store before serving results; stale or missing resources trigger a bounded refresh, and refresh failures fall back to the existing local data with a warning. `--data-source local` never refreshes, and `--data-source live` reads the API without mutating the local store.

Set `FLOW_NO_AUTO_REFRESH=1` to disable the pre-read freshness hook while preserving the selected data source.

Covered command paths:
- `flow-pp-cli projects`
- `flow-pp-cli projects get`
- `flow-pp-cli projects list`

JSON outputs that use the generated provenance envelope include freshness metadata at `meta.freshness`. This metadata describes the freshness decision for the covered command path; it does not claim full historical backfill or API-specific enrichment.

## Health Check

```bash
flow-pp-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `flow-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/flow-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\flow-pp-cli\config.toml` on Windows; `--home`, `FLOW_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `FLOW_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `FLOW_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `FLOW_COOKIES` | per_call | No | Cookie header for flow.google.com; an alternative to `auth login`. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `flow-pp-cli doctor` reports `agentcookie: detected` and `auth status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `flow-pp-cli doctor` to check credentials
- Check where cookies come from without printing them: `flow-pp-cli auth status`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **auth error / signed-out shell** — Run flow-pp-cli auth login --browser, or re-export cookies from a signed-in browser and run flow-pp-cli auth login --cookies-file <path>; check with flow-pp-cli auth status
- **PUBLIC_ERROR_UNUSUAL_ACTIVITY** — Stop submitting for 20 minutes; run flow-pp-cli pace before the next burst
- **download link expired** — Re-run flow-pp-cli media download; signed URLs are refreshed per run

## Discovery Signals

This CLI was generated with browser-captured traffic analysis.
- Target observed: https://flow.google.com/_/AiSandboxAngularFrontend/data/batchexecute
- Capture coverage: 68 API entries from 257 total network entries
- Reachability: standard_http (90% confidence)
- Protocols: google_batchexecute (95% confidence), rpc_envelope (90% confidence), ssr_embedded_data (85% confidence), rest_json (75% confidence), html_scrape (55% confidence)
- Auth signals: api_key — headers: X-Goog-Api-Key; api_key — query: auth, authuser, key
- Protection signals: captcha (85% confidence)
- Generation hints: has_rpc_envelope, weak_schema_confidence
- Candidate command ideas: create_GetAsyncData — Derived from observed POST /$rpc/google.internal.onegoogle.asyncdata.v1.AsyncDataService/GetAsyncData traffic.; create_batchexecute — Derived from observed POST /_/{__id}/data/batchexecute traffic.; create_log — Derived from observed POST /log traffic.; create_startup_config — Derived from observed POST /v1/survey/startup_config traffic.; create_trigger — Derived from observed POST /v1/survey/trigger traffic.; get_manifest.json — Derived from observed GET /_/{__id}/manifest.json traffic.

Warnings from discovery:
- empty_payload: API-looking request returned an empty or null payload; schema confidence is weak.
- empty_payload: API-looking request returned an empty or null payload; schema confidence is weak.
- empty_payload: API-looking request returned an empty or null payload; schema confidence is weak.
- empty_payload: API-looking request returned an empty or null payload; schema confidence is weak.
- empty_payload: API-looking request returned an empty or null payload; schema confidence is weak.
- raw_protocol_envelope: Response contains raw RPC transport markers that should be decoded before user-facing output.
- raw_protocol_envelope: Response contains raw RPC transport markers that should be decoded before user-facing output.
- raw_protocol_envelope: Response contains raw RPC transport markers that should be decoded before user-facing output.
- raw_protocol_envelope: Response contains raw RPC transport markers that should be decoded before user-facing output.
- raw_protocol_envelope: Response contains raw RPC transport markers that should be decoded before user-facing output.

---

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**gflow-cli**](https://github.com/ffroliva/gflow-cli) — Python (2452 stars)
- [**google-flow-mcp (abdureda1999-ai)**](https://github.com/abdureda1999-ai/google-flow-mcp) — JavaScript (100 stars)
- [**google-flow-mcp (miyakejima)**](https://github.com/miyakejima/google-flow-mcp) — JavaScript (55 stars)
- [**Google-Flow_MCP**](https://github.com/Mitanshp5/Google-Flow_MCP) — Python (27 stars)
- [**flow-mcp**](https://github.com/ByteLandTechnology/flow-mcp) — Rust (9 stars)

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
