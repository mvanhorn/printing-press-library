# Wikimedia Pageviews CLI

**Wikipedia traffic answers with correct zero handling: summaries, spikes, trending movers, and project health in one command.**

Covers every Wikimedia Analytics (AQS) metrics endpoint with typed flags, plus summary, compare, spikes, trending, breakdown, and health-report commands that fill missing days with zero and send requests one at a time so the API does not throttle you. No key needed.

## Install

The recommended path installs both the `wikimedia-pageviews-pp-cli` binary and the `pp-wikimedia-pageviews` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install wikimedia-pageviews
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install wikimedia-pageviews --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install wikimedia-pageviews --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install wikimedia-pageviews --agent claude-code
npx -y @mvanhorn/printing-press-library install wikimedia-pageviews --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/wikimedia-pageviews/cmd/wikimedia-pageviews-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/wikimedia-pageviews-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install wikimedia-pageviews --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-wikimedia-pageviews --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-wikimedia-pageviews --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install wikimedia-pageviews --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/wikimedia-pageviews-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/wikimedia-pageviews/cmd/wikimedia-pageviews-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "wikimedia-pageviews": {
      "command": "wikimedia-pageviews-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`wikimedia-pageviews-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `WIKIMEDIA_PAGEVIEWS_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `WIKIMEDIA_PAGEVIEWS_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export WIKIMEDIA_PAGEVIEWS_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
wikimedia-pageviews-pp-mcp --transport http
```

Set `WIKIMEDIA_PAGEVIEWS_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No authentication. Every request sends a descriptive User-Agent as Wikimedia requires. Requests are sent one at a time and retried with backoff on 429.

## Quick Start

```bash
# Check the install without touching the network
wikimedia-pageviews-pp-cli doctor --dry-run

# Headline stats for one article
wikimedia-pageviews-pp-cli summary Albert_Einstein --days 30

# Side-by-side totals for several articles
wikimedia-pageviews-pp-cli compare Albert_Einstein Marie_Curie --days 30

# What jumped in the top list
wikimedia-pageviews-pp-cli trending --project en.wikipedia --date 2026-12-02

```

## Unique Features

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

## Usage

Run `wikimedia-pageviews-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `WIKIMEDIA_PAGEVIEWS_CONFIG_DIR`, `WIKIMEDIA_PAGEVIEWS_DATA_DIR`, `WIKIMEDIA_PAGEVIEWS_STATE_DIR`, or `WIKIMEDIA_PAGEVIEWS_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `WIKIMEDIA_PAGEVIEWS_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export WIKIMEDIA_PAGEVIEWS_HOME=/srv/wikimedia-pageviews
wikimedia-pageviews-pp-cli doctor
```

Under `WIKIMEDIA_PAGEVIEWS_HOME=/srv/wikimedia-pageviews`, the four dirs resolve to `/srv/wikimedia-pageviews/config`, `/srv/wikimedia-pageviews/data`, `/srv/wikimedia-pageviews/state`, and `/srv/wikimedia-pageviews/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:WIKIMEDIA_PAGEVIEWS_HOME = "C:\srv\wikimedia-pageviews"
wikimedia-pageviews-pp-cli doctor
```

Under `$env:WIKIMEDIA_PAGEVIEWS_HOME = "C:\srv\wikimedia-pageviews"`, the four dirs resolve to `C:\srv\wikimedia-pageviews\config`, `C:\srv\wikimedia-pageviews\data`, `C:\srv\wikimedia-pageviews\state`, and `C:\srv\wikimedia-pageviews\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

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

Precedence matters in fleets: an ambient per-kind variable such as `WIKIMEDIA_PAGEVIEWS_DATA_DIR` overrides an explicit `--home` for that kind. Use `WIKIMEDIA_PAGEVIEWS_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `WIKIMEDIA_PAGEVIEWS_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `wikimedia-pageviews-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `wikimedia-pageviews-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `wikimedia-pageviews-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `WIKIMEDIA_PAGEVIEWS_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `WIKIMEDIA_PAGEVIEWS_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### bytes-difference

Bytes added or removed by edits

- **`wikimedia-pageviews-pp-cli bytes-difference absolute-aggregate`** - Absolute bytes changed over time for a project
- **`wikimedia-pageviews-pp-cli bytes-difference absolute-per-page`** - Absolute bytes changed over time for one page
- **`wikimedia-pageviews-pp-cli bytes-difference net-aggregate`** - Net bytes changed over time for a project
- **`wikimedia-pageviews-pp-cli bytes-difference net-per-page`** - Net bytes changed over time for one page

### edited-pages

Counts and top lists of edited pages

- **`wikimedia-pageviews-pp-cli edited-pages aggregate`** - Number of edited pages over time
- **`wikimedia-pageviews-pp-cli edited-pages new`** - Number of newly created pages over time
- **`wikimedia-pageviews-pp-cli edited-pages top-by-absolute-bytes-difference`** - Top 100 pages by absolute bytes changed
- **`wikimedia-pageviews-pp-cli edited-pages top-by-edits`** - Top 100 pages by edit count
- **`wikimedia-pageviews-pp-cli edited-pages top-by-net-bytes-difference`** - Top 100 pages by net bytes changed

### editors

Editor counts and top editors

- **`wikimedia-pageviews-pp-cli editors aggregate`** - Number of editors over time
- **`wikimedia-pageviews-pp-cli editors top-by-absolute-bytes-difference`** - Top 100 editors by absolute bytes changed
- **`wikimedia-pageviews-pp-cli editors top-by-edits`** - Top 100 editors by edit count
- **`wikimedia-pageviews-pp-cli editors top-by-net-bytes-difference`** - Top 100 editors by net bytes changed

### edits

Edit counts for a project or a page

- **`wikimedia-pageviews-pp-cli edits aggregate`** - Number of edits over time for a project
- **`wikimedia-pageviews-pp-cli edits per-page`** - Number of edits over time for one page

### legacy

Legacy pagecounts (December 2007 to August 2016)

- **`wikimedia-pageviews-pp-cli legacy <project>`** - Legacy pagecount time series for a project

### mediarequests

Wikimedia Commons media file request counts

- **`wikimedia-pageviews-pp-cli mediarequests aggregate`** - Media request time series across all files
- **`wikimedia-pageviews-pp-cli mediarequests per-file`** - Media request time series for one file
- **`wikimedia-pageviews-pp-cli mediarequests top`** - Top 1000 most requested media files for a day

### pageviews

Pageview counts per article, per project, and top lists

- **`wikimedia-pageviews-pp-cli pageviews aggregate`** - Pageview time series for a whole project (or all-projects)
- **`wikimedia-pageviews-pp-cli pageviews per-article`** - Pageview time series for one article
- **`wikimedia-pageviews-pp-cli pageviews top`** - Top 1000 most viewed articles for a day (or a month with --day all-days)
- **`wikimedia-pageviews-pp-cli pageviews top-by-country`** - Countries ranked by pageviews to a project for a month (views bucketed)
- **`wikimedia-pageviews-pp-cli pageviews top-per-country`** - Most viewed articles across all projects from one country for a day

### registered-users

New registered user counts

- **`wikimedia-pageviews-pp-cli registered-users <project>`** - Number of newly registered users over time

### unique-devices

Estimated unique devices visiting a project

- **`wikimedia-pageviews-pp-cli unique-devices <project>`** - Unique devices time series for a project


### attention-gap


- **`wikimedia-pageviews-pp-cli attention-gap`** - Ranks articles by views per edit to surface popular pages that get little editing.


### breakdown


- **`wikimedia-pageviews-pp-cli breakdown`** - Desktop vs mobile and human vs automated shares for an article, with a bot-suspect flag.


### health-report


- **`wikimedia-pageviews-pp-cli health-report`** - Monthly pageviews, unique devices, active editors, edits, and new users for a project in one table with month-over-month change.


### spikes


- **`wikimedia-pageviews-pp-cli spikes`** - Days where an article's views jumped well above its trailing median, with the multiplier.


### summary


- **`wikimedia-pageviews-pp-cli summary`** - Total, daily average, median, peak day, and change vs the previous window for one article, with missing days counted as zero.


### top-history


- **`wikimedia-pageviews-pp-cli top-history`** - Days an article appeared in saved top lists, its best rank, first and last appearance, and current streak.


### trending


- **`wikimedia-pageviews-pp-cli trending`** - Biggest risers, new entrants, and drop-outs in a project's top list versus the previous day, with Main_Page and Special: noise removed.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`wikimedia-pageviews-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`wikimedia-pageviews-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`wikimedia-pageviews-pp-cli learnings list`** - Inspect taught rows
- **`wikimedia-pageviews-pp-cli learnings forget <query>`** - Undo a teach
- **`wikimedia-pageviews-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`wikimedia-pageviews-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`wikimedia-pageviews-pp-cli teach-pattern`** - Install a query/resource template up front
- **`wikimedia-pageviews-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `WIKIMEDIA_PAGEVIEWS_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `wikimedia-pageviews-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
wikimedia-pageviews-pp-cli unique-devices mock-value --access-site all-sites --granularity daily --start 20261101 --end 20261103

# JSON for scripting and agents
wikimedia-pageviews-pp-cli unique-devices mock-value --access-site all-sites --granularity daily --start 20261101 --end 20261103 --json
# Filter to specific fields by name
wikimedia-pageviews-pp-cli unique-devices mock-value --access-site all-sites --granularity daily --start 20261101 --end 20261103 --json --select <field>[,<field>...]

# Dry run — show the request without sending
wikimedia-pageviews-pp-cli unique-devices mock-value --access-site all-sites --granularity daily --start 20261101 --end 20261103 --dry-run

# Agent mode — JSON + compact + no prompts in one flag
wikimedia-pageviews-pp-cli unique-devices mock-value --access-site all-sites --granularity daily --start 20261101 --end 20261103 --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
wikimedia-pageviews-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `wikimedia-pageviews-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/wikimedia-pageviews-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\wikimedia-pageviews-pp-cli\config.toml` on Windows; `--home`, `WIKIMEDIA_PAGEVIEWS_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `WIKIMEDIA_PAGEVIEWS_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `WIKIMEDIA_PAGEVIEWS_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **HTTP 429 Too Many Requests** — Wait a minute and retry; the CLI already backs off, so lower fan-out (fewer articles per compare).
- **404 Not Found for an article or date range** — AQS returns 404 for zero views or data not loaded yet; summary and compare treat it as zero. Check the title uses underscores.
- **Yesterday's numbers are missing** — Daily data loads after the day ends and can take up to 24 hours; use an earlier --end.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**mwviews**](https://github.com/mediawiki-utilities/python-mwviews) — Python
- [**pageviews (Pageviews Analysis)**](https://github.com/MusikAnimal/pageviews) — JavaScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
