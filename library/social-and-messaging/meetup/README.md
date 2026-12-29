# Meetup CLI

Public read-only Meetup.com event and group discovery API backed by Meetup's unauthenticated GraphQL endpoint (https://api.meetup.com/gql-ext). Supports event search by keyword/location/date/type, event details, group search, and group event listings without requiring a Meetup Pro API key.

## Install

The recommended path installs both the `meetup-pp-cli` binary and the `pp-meetup` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install meetup
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install meetup --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install meetup --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install meetup --agent claude-code
npx -y @mvanhorn/printing-press-library install meetup --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/social-and-messaging/meetup/cmd/meetup-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/meetup-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install meetup --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-meetup --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-meetup --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install meetup --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/meetup-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/social-and-messaging/meetup/cmd/meetup-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "meetup": {
      "command": "meetup-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`meetup-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `MEETUP_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `MEETUP_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export MEETUP_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
meetup-pp-mcp --transport http
```

Set `MEETUP_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

### 1. Install

See [Install](#install) above.

### 2. Verify Setup

```bash
meetup-pp-cli doctor
```

This checks your configuration.

### 3. Try Your First Command

```bash
meetup-pp-cli gql-ext-event --id 550e8400-e29b-41d4-a716-446655440000
```

## Usage

Run `meetup-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `MEETUP_CONFIG_DIR`, `MEETUP_DATA_DIR`, `MEETUP_STATE_DIR`, or `MEETUP_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `MEETUP_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export MEETUP_HOME=/srv/meetup
meetup-pp-cli doctor
```

Under `MEETUP_HOME=/srv/meetup`, the four dirs resolve to `/srv/meetup/config`, `/srv/meetup/data`, `/srv/meetup/state`, and `/srv/meetup/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:MEETUP_HOME = "C:\srv\meetup"
meetup-pp-cli doctor
```

Under `$env:MEETUP_HOME = "C:\srv\meetup"`, the four dirs resolve to `C:\srv\meetup\config`, `C:\srv\meetup\data`, `C:\srv\meetup\state`, and `C:\srv\meetup\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "meetup": {
      "command": "meetup-pp-mcp",
      "env": {
        "MEETUP_HOME": "/srv/meetup"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `MEETUP_DATA_DIR` overrides an explicit `--home` for that kind. Use `MEETUP_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `MEETUP_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `meetup-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `meetup-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `meetup-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `MEETUP_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `MEETUP_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### gql-ext-event

Manage gql ext event

- **`meetup-pp-cli gql-ext-event`** - Get full details for a Meetup event by ID

### gql-ext-event-search

Manage gql ext event search

- **`meetup-pp-cli gql-ext-event-search`** - Search upcoming public Meetup events

### gql-ext-group-by-urlname

Manage gql ext group by urlname

- **`meetup-pp-cli gql-ext-group-by-urlname`** - Get a Meetup group profile by urlname

### gql-ext-group-events

Manage gql ext group events

- **`meetup-pp-cli gql-ext-group-events`** - List upcoming or past events for a Meetup group

### gql-ext-group-search

Manage gql ext group search

- **`meetup-pp-cli gql-ext-group-search`** - Search public Meetup groups


### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`meetup-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`meetup-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`meetup-pp-cli learnings list`** - Inspect taught rows
- **`meetup-pp-cli learnings forget <query>`** - Undo a teach
- **`meetup-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`meetup-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`meetup-pp-cli teach-pattern`** - Install a query/resource template up front
- **`meetup-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `MEETUP_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `meetup-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
meetup-pp-cli gql-ext-event --id 550e8400-e29b-41d4-a716-446655440000

# JSON for scripting and agents
meetup-pp-cli gql-ext-event --id 550e8400-e29b-41d4-a716-446655440000 --json
# Filter to specific fields by name
meetup-pp-cli gql-ext-event --id 550e8400-e29b-41d4-a716-446655440000 --json --select <field>[,<field>...]

# Dry run — show the request without sending
meetup-pp-cli gql-ext-event --id 550e8400-e29b-41d4-a716-446655440000 --dry-run

# Agent mode — JSON + compact + no prompts in one flag
meetup-pp-cli gql-ext-event --id 550e8400-e29b-41d4-a716-446655440000 --agent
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
meetup-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `meetup-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/meetup-public-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\meetup-pp-cli\config.toml` on Windows; `--home`, `MEETUP_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `MEETUP_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `MEETUP_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

## HTTP Transport

This CLI uses Chrome-compatible HTTP transport for browser-facing endpoints. It does not require a resident browser process for normal API calls.

TLS certificates are verified by default. For a trusted development or self-signed endpoint only, pass `--insecure` for one invocation, set `MEETUP_SKIP_TLS_VERIFY=true` for the current environment, or set `skip_tls_verify = true` in the config file for a persistent override. `--insecure` overrides `--ca-cert` and `--tls-server-name`.

---

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
