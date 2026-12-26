# ChartQuery CLI

**Charts, diagrams, QR codes, barcodes and thermal labels from the terminal, plus CSV-to-chart, incremental diagram builds, free share re-renders and printer-file lint that never pay twice for the same image.**

Every ChartQuery endpoint is a command; image renderers write PNG, SVG or PDF to a file with --deliver file:<path>. On top: plot turns a CSV into a chart, build renders a docs folder of mermaid/d2/plantuml/graphviz sources incrementally, refill updates a shared chart for free, shares tracks link expiry, spend explains credit use, and label lint checks printer files before a print run.

## Install

The recommended path installs both the `chartquery-pp-cli` binary and the `pp-chartquery` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install chartquery
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install chartquery --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install chartquery --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install chartquery --agent claude-code
npx -y @mvanhorn/printing-press-library install chartquery --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/cmd/chartquery-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/chartquery-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install chartquery --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-chartquery --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-chartquery --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install chartquery --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/chartquery-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `CHARTQUERY_API_KEY` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/chartquery/cmd/chartquery-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "chartquery": {
      "command": "chartquery-pp-mcp",
      "env": {
        "CHARTQUERY_API_KEY": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`chartquery-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `CHARTQUERY_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `CHARTQUERY_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export CHARTQUERY_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
chartquery-pp-mcp --transport http
```

Set `CHARTQUERY_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Check config and auth wiring without a network call
chartquery-pp-cli doctor --dry-run

# Free call: confirms the key works and shows the remaining credits
chartquery-pp-cli usage --select credits,period

# A QR code to a file (3 credits)
chartquery-pp-cli qrcode --data https://www.chartquery.com --format png --deliver file:qr.png

# A chart from a CSV; the same command again costs nothing
chartquery-pp-cli plot sales.csv --type bar --x month --y revenue -o revenue.png

# List the diagram sources that would be rendered and their credit cost
chartquery-pp-cli build docs --format svg --dry-run

```

## Unique Features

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

## Usage

Run `chartquery-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml` and `data.db` (credit ledger, stored renders, shares, build state) |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `CHARTQUERY_CONFIG_DIR`, `CHARTQUERY_DATA_DIR`, `CHARTQUERY_STATE_DIR`, or `CHARTQUERY_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `CHARTQUERY_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export CHARTQUERY_HOME=/srv/chartquery
chartquery-pp-cli doctor
```

Under `CHARTQUERY_HOME=/srv/chartquery`, the four dirs resolve to `/srv/chartquery/config`, `/srv/chartquery/data`, `/srv/chartquery/state`, and `/srv/chartquery/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:CHARTQUERY_HOME = "C:\srv\chartquery"
chartquery-pp-cli doctor
```

Under `$env:CHARTQUERY_HOME = "C:\srv\chartquery"`, the four dirs resolve to `C:\srv\chartquery\config`, `C:\srv\chartquery\data`, `C:\srv\chartquery\state`, and `C:\srv\chartquery\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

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

Precedence matters in fleets: an ambient per-kind variable such as `CHARTQUERY_DATA_DIR` overrides an explicit `--home` for that kind. Use `CHARTQUERY_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `CHARTQUERY_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `chartquery-pp-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `chartquery-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `chartquery-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `CHARTQUERY_NO_LOCAL_DATA=1`. Reads go to the API, the response cache is off (`--no-cache`), and nothing new is written to the store (no ledger, render reuse or share records). Set it in an MCP host's `env` block and every command the server runs inherits it.

## Commands

### barcode

Manage barcode

- **`chartquery-pp-cli barcode`** - Generate a barcode. POST data. Default type is code128. Example: {"data":"ORDER-1042","type":"code128","format":"png"}

**Credit cost:** 3 credits per call

### chart

Manage chart

- **`chartquery-pp-cli chart ai`** - Generate a chart from a prompt. POST prompt (5-1000 chars). Optional raw_data and title. Example: {"prompt":"Bar chart of Q1 revenue: Jan 12, Feb 15, Mar 9","format":"png"}

**Credit cost:** 10 credits per call
- **`chartquery-pp-cli chart create`** - Render a Chart.js image. POST type and data with datasets. Do not wrap the config in query. Example: {"type":"bar","title":"Q1 revenue","format":"png","data":{"labels":["Jan","Feb","Mar"],"datasets":[{"label":"Revenue","data":[12,15,9]}]}}

**Credit cost:** 5 credits per call
- **`chartquery-pp-cli chart render`** - Render a previously saved chart by ID. Public, no API key required. Supports URL overrides for templates (?data1=, ?labels=, ?title=…).
- **`chartquery-pp-cli chart view`** - View a previously saved chart as an interactive HTML page. Public, no API key required. Iframe-embeddable.

### chartquery-jobs

Manage chartquery jobs

- **`chartquery-pp-cli chartquery-jobs <id>`** - Poll the status, progress (0–100) and result of a job started with `is_async=true`. Polling is free. Poll until `status` is terminal: `CompletedJob`, `Error`, `NotFound` or `BadRequest`.

### diagram

Manage diagram

- **`chartquery-pp-cli diagram ai`** - Generate a diagram from a prompt. POST prompt (5-1000 chars). Optional diagram_type (mermaid, d2, plantuml, graphviz). Example: {"prompt":"Flowchart: start, review, done","diagram_type":"mermaid","output_format":"png"}

**Credit cost:** 10 credits per call
- **`chartquery-pp-cli diagram create`** - Render a diagram. POST diagram_type and diagram_source. Do not send type, query, or format. Example: {"diagram_type":"mermaid","diagram_source":"graph TD; Start-->Review-->Done","output_format":"png"}

**Credit cost:** 5 credits per call
- **`chartquery-pp-cli diagram render`** - Render a previously saved diagram by ID. Public, no API key required. Supports ?format= and ?query= overrides.
- **`chartquery-pp-cli diagram view`** - View a previously saved diagram as an HTML page. Public, no API key required. Iframe-embeddable with inline SVG rendering.

### label

Manage label

- **`chartquery-pp-cli label compile`** - Compile a label to printer commands (tsc, zpl, epl, …). POST width, language, and elements. Text uses content and size (1-10), not text or fontSize. No barcode element. Example: {"width":40,"height":30,"unit":"mm","language":"zpl","elements":[{"type":"text","content":"ACME","x":10,"y":10,"size":2},{"type":"text","content":"SKU: BOX-12","x":10,"y":35,"size":2}]}

**Credit cost:** 3 credits per call
- **`chartquery-pp-cli label convert`** - Convert printer commands from one language to another. POST source, from, and to. from is the source language (tsc, zpl, epl, …). to is the target (tsc, zpl, escpos, …).

**Credit cost:** 5 credits per call
- **`chartquery-pp-cli label parse`** - Parse printer commands into structured elements. POST source and language (tsc, zpl, epl, …).

**Credit cost:** 1 credit per call
- **`chartquery-pp-cli label preview`** - Preview a thermal label. POST a JSON object with width and elements. Do not send query. Text items use content and size (1-10 magnification), not text or fontSize. No barcode element; use /v1/barcode. Example: {"width":40,"height":30,"unit":"mm","language":"tsc","format":"png","elements":[{"type":"text","content":"Order: 1042","x":10,"y":10,"size":2},{"type":"text","content":"SKU: BOX-12","x":10,"y":35,"size":2}]}

**Credit cost:** 3 credits per call
- **`chartquery-pp-cli label render`** - Render a previously saved label by ID. Public, no API key required. Supports ?format= override.
- **`chartquery-pp-cli label validate`** - Validate printer commands. POST source (the raw commands) and language (tsc, zpl, epl, …).

**Credit cost:** 1 credit per call
- **`chartquery-pp-cli label view`** - View a previously saved label as an HTML page. Public, no API key required. Iframe-embeddable with inline SVG rendering.

### qrcode

Manage qrcode

- **`chartquery-pp-cli qrcode`** - Generate a QR code. POST data (URL, text, vCard, WiFi). Example: {"data":"https://example.com","format":"png"}

**Credit cost:** 3 credits per call

### stats

Manage stats

- **`chartquery-pp-cli stats`** - Infrastructure health for an engine or endpoint over the last hour. Not scoped to your account or tenant. Enabled per account: HTTP 403 means contact support to activate it.

### usage

Manage usage

- **`chartquery-pp-cli usage`** - Return this account's ChartQuery usage and credit balance. No body. Requires an API key.


### Workflow commands

- **`chartquery-pp-cli plot [file]`** - CSV/JSON file or inline values to a chart image (`-o`); identical renders are reused for 0 credits.
- **`chartquery-pp-cli build [dir|file|-]`** - Render mermaid, d2, plantuml, graphviz and dbml sources next to themselves; only changed sources are re-rendered.
- **`chartquery-pp-cli refill [share-id|latest]`** - Re-render a chart share through its public render link with new labels, first-series data, title or size; no key, no credits.
- **`chartquery-pp-cli shares`** - List the shares this CLI recorded and their expiry (local store only).
- **`chartquery-pp-cli spend`** - Credits from the local ledger, grouped by endpoint, day, kind or command, plus the live balance.
- **`chartquery-pp-cli label lint [files...]`** - Validate and parse printer files in one report; exit 6 when any file has errors.
- **`chartquery-pp-cli batch [kind] [values...]`** - Render many QR codes, barcodes, charts, diagrams or labels into a folder with a manifest, a credit budget and resume.
- **`chartquery-pp-cli wait [job-id]`** - Block until an `--is-async` job finishes, then print it.
- **`chartquery-pp-cli request [path]`** - Call any ChartQuery API path (GET or POST); image answers go to `-o`.

### Images and share links

Generated renderers (`chart create`, `diagram create`, `qrcode`, `barcode`, `label preview`, the `ai` and `render` commands) write the image with `--deliver file:<path>`; `plot`, `build`, `refill` and `request` take `-o/--output`. `--share` returns view, render and embed links that last 3 days. Known limitation: a generated renderer run with `--share --json` exits with "binary response cannot be rendered as structured output"; run it without `--json`, or use `plot --share --json` for charts. Render and view by id, and `refill`, use public links and need no API key. `diagram ai` uses POST; the GET form of `/v1/diagram/ai` is not exposed.

### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`chartquery-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`chartquery-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`chartquery-pp-cli learnings list`** - Inspect taught rows
- **`chartquery-pp-cli learnings forget <query>`** - Undo a teach
- **`chartquery-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`chartquery-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`chartquery-pp-cli teach-pattern`** - Install a query/resource template up front
- **`chartquery-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `CHARTQUERY_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `chartquery-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
chartquery-pp-cli shares

# JSON for scripting and agents
chartquery-pp-cli usage --json
# Filter to specific fields by name
chartquery-pp-cli usage --json --select credits.remaining,period.end

# Dry run — show the request without sending
chartquery-pp-cli barcode --data ORDER-1042 --format png --dry-run

# An image answer goes to a file, not to --json
chartquery-pp-cli barcode --data ORDER-1042 --format png --deliver file:order.png

# Agent mode — JSON + compact + no prompts in one flag
chartquery-pp-cli spend --since 7d --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Spends credits** - render commands cost credits and write image files; `--share` publishes a public link for 3 days. Nothing on ChartQuery can be updated or deleted from the CLI
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error (also a failed item in `build` or `batch`), `6` invalid input (`label lint` found errors), `7` rate limited, `10` config error.

## Health Check

```bash
chartquery-pp-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `chartquery-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/chartquery-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\chartquery-pp-cli\config.toml` on Windows; `--home`, `CHARTQUERY_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `CHARTQUERY_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `CHARTQUERY_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `CHARTQUERY_API_KEY` | per_call | Yes | API key, sent in the `x-api-key` header. Not needed for public render/view commands or `refill`. |

There is no browser login: `chartquery-pp-cli auth setup` prints where to get a key, `echo "$KEY" | chartquery-pp-cli auth set-token` stores it, and `chartquery-pp-cli auth status` shows which source is used.

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `chartquery-pp-cli doctor` reports `agentcookie: detected` and `auth status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `chartquery-pp-cli doctor` to check credentials
- Verify the environment variable is set: `echo $CHARTQUERY_API_KEY`
**Not found errors (exit code 3)**
- Check the share or job ID is correct
- Shares expire after 3 days: `chartquery-pp-cli shares --all` lists the recorded ones with their expiry

### API-specific
- **HTTP 401 with 'Rate limit exceeded'** — Slow down or lower --concurrency on batch and build; ChartQuery also uses 401 for rate limiting
- **HTTP 402 Payment required** — Out of credits: check chartquery-pp-cli usage and top up in the dashboard
- **binary response cannot be rendered as structured output** — Image commands write files: add --deliver file:out.png (or -o on plot, build, refill, request). For a share link, drop --json on generated renderers (chart create --share, qrcode --share) or use plot --share --json
- **HTTP 403 on stats** — Engine stats are enabled per account; contact ChartQuery support to activate them
- **refill answers 410 Gone** — Shares expire after three days: render again with plot --share and use the new id

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**chartquery-cli**](https://github.com/chartquery/chartquery-cli) — TypeScript
- [**chartquery-mcp**](https://github.com/chartquery/chartquery-mcp) — TypeScript
- [**chartquery-python**](https://github.com/chartquery/chartquery-python) — Python
- [**chartquery-node**](https://github.com/chartquery/chartquery-node) — TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
