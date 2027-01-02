# Lobsters CLI

**Read Lobsters hot and new stories, tags and threaded comment discussions from the terminal, with a local store that remembers what you already saw.**

Every public Lobsters JSON feed as a typed command: hottest, newest, active, tags, categories, domains, users and stories. On top: thread renders comment trees, unseen shows only new stories, radar merges the feeds you follow, and trends and rising surface what is gaining ground. No account or API key.

## Install

The recommended path installs both the `lobsters-pp-cli` binary and the `pp-lobsters` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install lobsters
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install lobsters --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install lobsters --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install lobsters --agent claude-code
npx -y @mvanhorn/printing-press-library install lobsters --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/cmd/lobsters-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/lobsters-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install lobsters --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-lobsters --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-lobsters --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install lobsters --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/lobsters-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/lobsters/cmd/lobsters-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "lobsters": {
      "command": "lobsters-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`lobsters-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `LOBSTERS_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `LOBSTERS_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export LOBSTERS_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
lobsters-pp-mcp --transport http
```

Set `LOBSTERS_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

Lobsters' public JSON needs no account or API key. The CLI only reads.

## Quick Start

```bash
# Check the install without touching the network
lobsters-pp-cli doctor --dry-run

# What is on the front page right now
lobsters-pp-cli stories hottest --agent --select short_id,title,score,comment_count,tags

# Read the best subtrees of one discussion
lobsters-pp-cli thread xibh7v --top 3

# Follow specific topics
lobsters-pp-cli tags stories go,rust

# Only stories you have not seen yet
lobsters-pp-cli unseen --feed newest --mark

```

## Unique Features

### Reading discussions
- **`thread`** — Read a story's comments as a real threaded tree, trimmed to the top subtrees or one commenter.

  _Reach for this when an agent needs the shape of a discussion without paying for every comment._

  ```bash
  lobsters-pp-cli thread xibh7v --top 3 --agent
  ```
- **`radar`** — One deduplicated list across the tags, domains and users you follow, with which feed matched each story.

  _Use when interests span several tags, domains or submitters and you want a single list._

  ```bash
  lobsters-pp-cli radar --tags go,rust --users jcs --agent
  ```
- **`dossier`** — A computed activity summary for one user: tag mix, mean score, self-authored ratio, top domains and inviter.

  _Use when profiling a submitter instead of hand-joining two endpoints._

  ```bash
  lobsters-pp-cli dossier jcs --agent
  ```

### Local tracking over time
- **`unseen`** — Show only the stories in a feed you have not seen yet, and optionally mark them seen with --mark.

  _Use for recurring digests so the same stories are not reported twice._

  ```bash
  lobsters-pp-cli unseen --feed hottest --mark --agent
  ```
- **`trends`** — See which tags or domains gained stories, score and comments versus the previous window.

  _Use to answer what topics are gaining ground on Lobsters this week._

  ```bash
  lobsters-pp-cli trends --by tag --window 7d --agent
  ```
- **`rising`** — Rank stories by score and comment gain per hour since your last observation; the first run records the baseline.

  _Use to catch stories that are taking off before they hit the top of the front page._

  ```bash
  lobsters-pp-cli rising --feed newest --agent
  ```

## Recipes

### Compact front page for an agent

```bash
lobsters-pp-cli stories hottest --agent --select short_id,title,url,score,comment_count
```

Narrow each story to the fields a summarizer needs.

### Top comment subtrees as markdown

```bash
lobsters-pp-cli thread xibh7v --top 3 --format markdown --human-friendly
```

Render the best parts of a discussion as markdown, even when piped.

### Daily digest without repeats

```bash
lobsters-pp-cli unseen --feed hottest --mark --agent
```

Each run reports only stories not seen in earlier runs.

### Topic momentum this week

```bash
lobsters-pp-cli trends --by tag --window 7d
```

Compare tag activity with the previous week from synced data.

## Usage

Run `lobsters-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `LOBSTERS_CONFIG_DIR`, `LOBSTERS_DATA_DIR`, `LOBSTERS_STATE_DIR`, or `LOBSTERS_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `LOBSTERS_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export LOBSTERS_HOME=/srv/lobsters
lobsters-pp-cli doctor
```

Under `LOBSTERS_HOME=/srv/lobsters`, the four dirs resolve to `/srv/lobsters/config`, `/srv/lobsters/data`, `/srv/lobsters/state`, and `/srv/lobsters/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:LOBSTERS_HOME = "C:\srv\lobsters"
lobsters-pp-cli doctor
```

Under `$env:LOBSTERS_HOME = "C:\srv\lobsters"`, the four dirs resolve to `C:\srv\lobsters\config`, `C:\srv\lobsters\data`, `C:\srv\lobsters\state`, and `C:\srv\lobsters\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "lobsters": {
      "command": "lobsters-pp-mcp",
      "env": {
        "LOBSTERS_HOME": "/srv/lobsters"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `LOBSTERS_DATA_DIR` overrides an explicit `--home` for that kind. Use `LOBSTERS_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `LOBSTERS_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `lobsters-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `lobsters-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `lobsters-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `LOBSTERS_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `LOBSTERS_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### categories

Stories grouped by tag category

- **`lobsters-pp-cli categories <category>`** - Recent stories for a tag category such as languages, os, practices or tools

### domains

Stories by linked domain

- **`lobsters-pp-cli domains <domain>`** - Stories that link to a domain, e.g. github.com

### stories

Lobsters story feeds and single stories with comments

- **`lobsters-pp-cli stories active`** - Stories with the most recent comment activity (25 per page)
- **`lobsters-pp-cli stories get`** - One story with its full flat comment list (depth and parent_comment on each comment)
- **`lobsters-pp-cli stories hottest`** - Front page stories ranked by hotness (25 per page)
- **`lobsters-pp-cli stories list`** - Newest stories (first page); this is the feed 'sync' stores locally for search and trends
- **`lobsters-pp-cli stories newest`** - Most recently submitted stories (25 per page)

### tags

Lobsters tags and per-tag story feeds

- **`lobsters-pp-cli tags list`** - Every tag with its description, category and media flag
- **`lobsters-pp-cli tags stories`** - Stories for one tag or a comma-separated list of tags (e.g. go,rust)

### users

Lobsters user profiles and submissions

- **`lobsters-pp-cli users get`** - User profile: karma, account age, inviter, about text
- **`lobsters-pp-cli users stories`** - Stories submitted by a user (25 per page)


### dossier


- **`lobsters-pp-cli dossier`** - A computed activity summary for one user: tag mix, mean score, self-authored ratio, top domains and inviter.


### radar


- **`lobsters-pp-cli radar`** - One deduplicated list across the tags, domains and users you follow, with which feed matched each story.


### rising


- **`lobsters-pp-cli rising`** - Rank stories by score and comment gain per hour since your last observation; the first run records the baseline.


### thread


- **`lobsters-pp-cli thread`** - Read a story's comments as a real threaded tree, trimmed to the top subtrees or one commenter.


### trends


- **`lobsters-pp-cli trends`** - See which tags or domains gained stories, score and comments versus the previous window.


### unseen


- **`lobsters-pp-cli unseen`** - Show only the stories in a feed you have not seen yet, and optionally mark them seen with --mark.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`lobsters-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`lobsters-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`lobsters-pp-cli learnings list`** - Inspect taught rows
- **`lobsters-pp-cli learnings forget <query>`** - Undo a teach
- **`lobsters-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`lobsters-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`lobsters-pp-cli teach-pattern`** - Install a query/resource template up front
- **`lobsters-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `LOBSTERS_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `lobsters-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
lobsters-pp-cli stories list

# JSON for scripting and agents
lobsters-pp-cli stories list --json
# Filter to specific fields
lobsters-pp-cli stories list --json --select short_id,created_at,title

# Dry run — show the request without sending
lobsters-pp-cli stories list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
lobsters-pp-cli stories list --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Freshness

This CLI owns bounded freshness for registered store-backed read command paths. In `--data-source auto` mode, covered commands check the local SQLite store before serving results; stale or missing resources trigger a bounded refresh, and refresh failures fall back to the existing local data with a warning. `--data-source local` never refreshes, and `--data-source live` reads the API without mutating the local store.

Set `LOBSTERS_NO_AUTO_REFRESH=1` to disable the pre-read freshness hook while preserving the selected data source.

Covered command paths:
- `lobsters-pp-cli stories`
- `lobsters-pp-cli stories get`
- `lobsters-pp-cli stories list`
- `lobsters-pp-cli tags`
- `lobsters-pp-cli tags list`

JSON outputs that use the generated provenance envelope include freshness metadata at `meta.freshness`. This metadata describes the freshness decision for the covered command path; it does not claim full historical backfill or API-specific enrichment.

## Health Check

```bash
lobsters-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `lobsters-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/lobsters-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\lobsters-pp-cli\config.toml` on Windows; `--home`, `LOBSTERS_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `LOBSTERS_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `LOBSTERS_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run `lobsters-pp-cli tags list` to check a tag slug, or double-check the username or story short_id

### API-specific
- **HTTP 404 for a tag or user** — Check the slug with 'lobsters-pp-cli tags list' or the exact username; users have no /u/ route
- **trends shows few or stale rows** — Run 'lobsters-pp-cli sync' first, then re-run trends
- **rising lists nothing** — The first run only records a baseline; run rising again later to see score gains

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**neonmodem**](https://github.com/mrusme/neonmodem) — Go
- [**lobsters**](https://github.com/xfbs/lobsters) — Rust

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
