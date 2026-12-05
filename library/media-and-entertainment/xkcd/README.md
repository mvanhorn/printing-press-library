# xkcd CLI

**Every xkcd comic in a local searchable archive, with ranked topic lookup, citations and a polite sync.**

Fetch the latest, a specific, or a random comic, then sync the whole archive once and search titles, alt text and transcripts offline. relevant finds the comic to cite for a topic, cite formats it for Markdown or Slack, and fresh tells a bot exactly which comics are new.

## Install

The recommended path installs both the `xkcd-pp-cli` binary and the `pp-xkcd` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install xkcd
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install xkcd --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install xkcd --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install xkcd --agent claude-code
npx -y @mvanhorn/printing-press-library install xkcd --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/xkcd/cmd/xkcd-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/xkcd-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine xkcd-pp-cli`. On Unix, mark it executable: `chmod +x xkcd-pp-cli`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install xkcd --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-xkcd --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-xkcd --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install xkcd --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/xkcd-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/xkcd/cmd/xkcd-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "xkcd": {
      "command": "xkcd-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`xkcd-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `XKCD_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `XKCD_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export XKCD_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
xkcd-pp-mcp --transport http
```

Set `XKCD_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No authentication. The xkcd JSON interface is public and keyless. Sync uses a small worker pool (default 4, max 8) with a delay between each worker's requests to stay polite.

## Quick Start

```bash
# Check the install without touching the network
xkcd-pp-cli doctor --dry-run

# Fetch the current comic
xkcd-pp-cli comics latest

# Fetch a specific comic by number
xkcd-pp-cli comics get 614

# Download every comic's metadata into the local store (incremental after the first run)
xkcd-pp-cli sync

# Find the comic to cite for a topic
xkcd-pp-cli relevant "standards" --limit 3

```

## Unique Features

### Find and cite the right comic
- **`relevant`** — Find the best comic to cite for a topic, ranked by title, alt text and transcript matches with a snippet.

  _Reach for this when asked 'is there an xkcd for this?' instead of guessing a comic number._

  ```bash
  xkcd-pp-cli relevant "password strength" --limit 3 --agent
  ```
- **`cite`** — Ready-to-paste citations for one or more comics in Markdown, Slack, plain text, HTML or BibTeX.

  _Use it when quoting a comic so the number, title, link and alt text are exact._

  ```bash
  xkcd-pp-cli cite 927 --format md
  ```
- **`refs`** — Find xkcd references in text and check each number exists and, with --claim, that the nearby title matches.

  _Run it on drafted text to catch wrong or invented comic numbers before publishing._

  ```bash
  xkcd-pp-cli refs notes.md --claim
  ```

### Keep up with new comics
- **`fresh`** — Show only comics you have not seen yet, filling gaps when several came out; --exit-code returns 2 when nothing is new.

  _Use it in bots and cron jobs to post each new comic exactly once._

  ```bash
  xkcd-pp-cli fresh --mark-seen --agent
  ```
- **`mirror`** — Keep a resumable, polite local mirror of comic images plus a manifest.json.

  _Use it for offline archives without hammering xkcd.com._

  ```bash
  xkcd-pp-cli mirror --dir ./xkcd-images --since-num 3300
  ```

### Browse the archive by date
- **`on-this-day`** — List comics published on a calendar day across every year.

  _Use it for anniversary or throwback posts._

  ```bash
  xkcd-pp-cli on-this-day --date 04-01
  ```
- **`published`** — List comics from a year, month, or date range, sorted by date.

  _Use it to answer 'what came out in 2009' without paging through the archive._

  ```bash
  xkcd-pp-cli published --year 2009 --select num,title --agent
  ```

## Recipes

### Relevant comic for a topic

```bash
xkcd-pp-cli relevant "password strength" --limit 3 --agent --select num,title,url,alt
```

Ranks synced comics by title, alt text and transcript matches and returns only the fields an agent needs to quote.

### Markdown citation

```bash
xkcd-pp-cli cite 927 --format md
```

Prints a linked title plus the alt text as a quote.

### Bot loop

```bash
xkcd-pp-cli fresh --mark-seen --agent
```

Prints comics newer than the last run and remembers them; add --exit-code to get exit 2 when nothing is new (fresh reuses exit 2 as a "nothing new" signal, not a usage error).

### Comics from a year

```bash
xkcd-pp-cli published --year 2009 --agent --select num,title,date
```

Lists every 2009 comic from the local archive.

## Usage

Run `xkcd-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `XKCD_CONFIG_DIR`, `XKCD_DATA_DIR`, `XKCD_STATE_DIR`, or `XKCD_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `XKCD_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export XKCD_HOME=/srv/xkcd
xkcd-pp-cli doctor
```

Under `XKCD_HOME=/srv/xkcd`, the four dirs resolve to `/srv/xkcd/config`, `/srv/xkcd/data`, `/srv/xkcd/state`, and `/srv/xkcd/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:XKCD_HOME = "C:\srv\xkcd"
xkcd-pp-cli doctor
```

Under `$env:XKCD_HOME = "C:\srv\xkcd"`, the four dirs resolve to `C:\srv\xkcd\config`, `C:\srv\xkcd\data`, `C:\srv\xkcd\state`, and `C:\srv\xkcd\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "xkcd": {
      "command": "xkcd-pp-mcp",
      "env": {
        "XKCD_HOME": "/srv/xkcd"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `XKCD_DATA_DIR` overrides an explicit `--home` for that kind. Use `XKCD_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `XKCD_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `xkcd-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `xkcd-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `xkcd-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `XKCD_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` refuses to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `XKCD_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### comics

Fetch xkcd comics from the official JSON interface

- **`xkcd-pp-cli comics get`** - Get a comic by number (comic 404 intentionally does not exist)
- **`xkcd-pp-cli comics latest`** - Get the current (latest) comic


### cite


- **`xkcd-pp-cli cite`** - Ready-to-paste citations for one or more comics in Markdown, Slack, plain text, HTML or BibTeX.


### fresh


- **`xkcd-pp-cli fresh`** - Show only comics you have not seen yet, filling gaps when several came out; --exit-code returns 2 when nothing is new.


### mirror


- **`xkcd-pp-cli mirror`** - Keep a resumable, polite local mirror of comic images plus a manifest.json.


### on-this-day


- **`xkcd-pp-cli on-this-day`** - List comics published on a calendar day across every year.


### published


- **`xkcd-pp-cli published`** - List comics from a year, month, or date range, sorted by date.


### refs


- **`xkcd-pp-cli refs`** - Find xkcd references in text and check each number exists and, with --claim, that the nearby title matches.


### relevant


- **`xkcd-pp-cli relevant`** - Find the best comic to cite for a topic, ranked by title, alt text and transcript matches with a snippet.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`xkcd-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`xkcd-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`xkcd-pp-cli learnings list`** - Inspect taught rows
- **`xkcd-pp-cli learnings forget <query>`** - Undo a teach
- **`xkcd-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`xkcd-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`xkcd-pp-cli teach-pattern`** - Install a query/resource template up front
- **`xkcd-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `XKCD_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `xkcd-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
xkcd-pp-cli comics get 614

# JSON for scripting and agents
xkcd-pp-cli comics get 614 --json
# Filter to specific fields
xkcd-pp-cli comics get 614 --json --select num,title,safe_title

# Dry run — show the request without sending
xkcd-pp-cli comics get 614 --dry-run

# Agent mode — JSON + compact + no prompts in one flag
xkcd-pp-cli comics get 614 --agent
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
xkcd-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `xkcd-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/xkcd-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\xkcd-pp-cli\config.toml` on Windows; `--home`, `XKCD_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `XKCD_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `XKCD_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Comic 404 does not exist by design; run `xkcd-pp-cli comics latest` to see the current number

### API-specific
- **comics get 404 exits with an HTTP 404 error** — Comic #404 intentionally does not exist; pick another number
- **relevant, search, on-this-day, published or mirror returns nothing** — Run xkcd-pp-cli sync first; these read the local archive (a first full sync takes a few minutes)
- **Newer comics have empty transcripts** — xkcd stopped publishing transcripts for most recent comics; search titles and alt text instead

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**evaporei/xkcd**](https://github.com/evaporei/xkcd) — Rust
- [**dotcs/xkcd-cli**](https://github.com/dotcs/xkcd-cli) — Python
- [**trapd00r/xkcd**](https://github.com/trapd00r/xkcd) — Perl
- [**alessio/xkcdfind**](https://github.com/alessio/xkcdfind) — Go
- [**bradendubois/xkcd**](https://github.com/bradendubois/xkcd) — Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
