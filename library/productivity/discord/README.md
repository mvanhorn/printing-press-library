# Discord CLI

Preview of the Discord v10 HTTP API specification. See https://discord.com/developers/docs for more details.

Learn more at [Discord](https://discord.com/developers/docs).

Created by [@mvanhorn](https://github.com/mvanhorn) (Hunter Veltri).
Contributors: [@cathrynlavery](https://github.com/cathrynlavery) (Cathryn Lavery), [@giuseppebisemi](https://github.com/giuseppebisemi) (Giuseppe Bisemi).

## Install

The recommended path installs both the `discord-pp-cli` binary and the `pp-discord` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install discord
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install discord --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install discord --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install discord --agent claude-code
npx -y @mvanhorn/printing-press-library install discord --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.6 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/productivity/discord/cmd/discord-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/discord-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install discord --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-discord --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-discord --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install discord --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/discord-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `DISCORD_BOT_TOKEN` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/productivity/discord/cmd/discord-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "discord": {
      "command": "discord-pp-mcp",
      "env": {
        "DISCORD_APPLICATION_ID": "<application_id>",
        "DISCORD_CHANNEL_ID": "<channel_id>",
        "DISCORD_GUILD_ID": "<guild_id>",
        "DISCORD_GUILD_SCHEDULED_EVENT_ID": "<guild_scheduled_event_id>",
        "DISCORD_SKU_ID": "<sku_id>",
        "DISCORD_BOT_TOKEN": "<your-key>"
      }
    }
  }
}
```

</details>

## Quick Start

### 1. Install

See [Install](#install) above.

### 2. Set Up Credentials

Set the endpoint variables for the tenant, workspace, or API version you want this CLI to use:

```bash
export DISCORD_APPLICATION_ID="<application_id>"
export DISCORD_CHANNEL_ID="<channel_id>"
export DISCORD_GUILD_ID="<guild_id>"
export DISCORD_GUILD_SCHEDULED_EVENT_ID="<guild_scheduled_event_id>"
export DISCORD_SKU_ID="<sku_id>"
```

Get your API key from your API provider's developer portal. The key typically looks like a long alphanumeric string.

```bash
export DISCORD_BOT_TOKEN="<paste-your-key>"
```

To persist credentials, use `discord-pp-cli auth set-token <token>`. Stored secrets live in `credentials.toml` under the data directory, not in `config.toml`.

### 3. Verify Setup

```bash
discord-pp-cli doctor
```

This checks your configuration and credentials.

### 4. Try Your First Command

```bash
discord-pp-cli applications get mock-value
```

## Usage

Run `discord-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `DISCORD_CONFIG_DIR`, `DISCORD_DATA_DIR`, `DISCORD_STATE_DIR`, or `DISCORD_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `DISCORD_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export DISCORD_HOME=/srv/discord
discord-pp-cli doctor
```

Under `DISCORD_HOME=/srv/discord`, the four dirs resolve to `/srv/discord/config`, `/srv/discord/data`, `/srv/discord/state`, and `/srv/discord/cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "discord": {
      "command": "discord-pp-mcp",
      "env": {
        "DISCORD_HOME": "/srv/discord"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `DISCORD_DATA_DIR` overrides an explicit `--home` for that kind. Use `DISCORD_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `DISCORD_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `discord-pp-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

## Commands

### applications

Manage applications

- **`discord-pp-cli applications get`** - Get
- **`discord-pp-cli applications get-my`** - Get my
- **`discord-pp-cli applications update`** - Update
- **`discord-pp-cli applications update-my`** - Update my

### channels

Manage channels

- **`discord-pp-cli channels delete`** - Delete
- **`discord-pp-cli channels get`** - Get
- **`discord-pp-cli channels update`** - Update

### gateway

Manage gateway

- **`discord-pp-cli gateway get`** - Get
- **`discord-pp-cli gateway get-bot`** - Get bot

### guilds

Manage guilds

- **`discord-pp-cli guilds get`** - Get
- **`discord-pp-cli guilds get-template`** - Get template
- **`discord-pp-cli guilds update`** - Update

### interactions

Manage interactions


### invites

Manage invites

- **`discord-pp-cli invites resolve`** - Resolve
- **`discord-pp-cli invites revoke`** - Revoke

### lobbies

Manage lobbies

- **`discord-pp-cli lobbies create-lobby`** - Create lobby
- **`discord-pp-cli lobbies create-or-join-lobby`** - Create or join lobby
- **`discord-pp-cli lobbies delete-lobby`** - Deletes the specified lobby if it exists. It is safe to call even if the lobby is already deleted.
- **`discord-pp-cli lobbies edit-lobby`** - Edit lobby
- **`discord-pp-cli lobbies get-lobby`** - Get lobby

### oauth2

Manage oauth2

- **`discord-pp-cli oauth2 get-my-application`** - Get my application
- **`discord-pp-cli oauth2 get-my-authorization`** - Get my authorization
- **`discord-pp-cli oauth2 get-openid-connect-userinfo`** - Get openid connect userinfo
- **`discord-pp-cli oauth2 get-public-keys`** - Get public keys

### partner-sdk

Manage partner sdk

- **`discord-pp-cli partner-sdk bot-token`** - Bot token
- **`discord-pp-cli partner-sdk bot-unmerge-provisional-account`** - Bot unmerge provisional account
- **`discord-pp-cli partner-sdk token`** - Token
- **`discord-pp-cli partner-sdk unmerge-provisional-account`** - Unmerge provisional account
- **`discord-pp-cli partner-sdk update-user-message-external-moderation-metadata`** - Update the external moderation metadata for a user message (DM).

### skus

Manage skus


### soundboard-default-sounds

Manage soundboard default sounds

- **`discord-pp-cli soundboard-default-sounds`** - Get

### stage-instances

Manage stage instances

- **`discord-pp-cli stage-instances create`** - Create
- **`discord-pp-cli stage-instances delete`** - Delete
- **`discord-pp-cli stage-instances get`** - Get
- **`discord-pp-cli stage-instances update`** - Update

### sticker-packs

Manage sticker packs

- **`discord-pp-cli sticker-packs get`** - Get
- **`discord-pp-cli sticker-packs list`** - List

### stickers

Manage stickers

- **`discord-pp-cli stickers <sticker_id>`** - Get

### users

Manage users

- **`discord-pp-cli users create-dm`** - Create dm
- **`discord-pp-cli users delete-application-role-connection`** - Delete application role connection
- **`discord-pp-cli users get`** - Get
- **`discord-pp-cli users get-application-role-connection`** - Get application role connection
- **`discord-pp-cli users get-current-application-entitlements`** - Get current application entitlements
- **`discord-pp-cli users get-my`** - Get my
- **`discord-pp-cli users get-my-guild-member`** - Get my guild member
- **`discord-pp-cli users leave-guild`** - Leave guild
- **`discord-pp-cli users list-my-connections`** - List my connections
- **`discord-pp-cli users list-my-guilds`** - List my guilds
- **`discord-pp-cli users update-application-role-connection`** - Update application role connection
- **`discord-pp-cli users update-my`** - Update my

### voice

Manage voice

- **`discord-pp-cli voice`** - List regions

### webhooks

Manage webhooks

- **`discord-pp-cli webhooks delete`** - Delete
- **`discord-pp-cli webhooks delete-by-token`** - Delete by token
- **`discord-pp-cli webhooks execute`** - Execute
- **`discord-pp-cli webhooks get`** - Get
- **`discord-pp-cli webhooks get-by-token`** - Get by token
- **`discord-pp-cli webhooks update`** - Update
- **`discord-pp-cli webhooks update-by-token`** - Update by token


### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`discord-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`discord-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`discord-pp-cli learnings list`** - Inspect taught rows
- **`discord-pp-cli learnings forget <query>`** - Undo a teach
- **`discord-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`discord-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`discord-pp-cli teach-pattern`** - Install a query/resource template up front
- **`discord-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `DISCORD_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `discord-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
discord-pp-cli applications get mock-value

# JSON for scripting and agents
discord-pp-cli applications get mock-value --json

# Filter to specific fields
discord-pp-cli applications get mock-value --json --select id,name,status

# Dry run — show the request without sending
discord-pp-cli applications get mock-value --dry-run

# Agent mode — JSON + compact + no prompts in one flag
discord-pp-cli applications get mock-value --agent
```

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select id,name` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit retries** - add `--idempotent` to create retries and add `--ignore-missing` to delete retries when a no-op success is acceptable
- **Confirmable** - `--yes` for explicit confirmation of destructive actions
- **Piped input** - write commands can accept structured input when their help lists `--stdin`
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `7` rate limited, `10` config error.

## Runtime Endpoint

This CLI resolves endpoint placeholders at runtime, so one installed binary can target different tenants or API versions without regeneration.

Endpoint environment variables:
- `DISCORD_APPLICATION_ID` resolves `{application_id}`
- `DISCORD_CHANNEL_ID` resolves `{channel_id}`
- `DISCORD_GUILD_ID` resolves `{guild_id}`
- `DISCORD_GUILD_SCHEDULED_EVENT_ID` resolves `{guild_scheduled_event_id}`
- `DISCORD_SKU_ID` resolves `{sku_id}`

Base URL: `https://discord.com/api/v10`

## Health Check

```bash
discord-pp-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `discord-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/discord-pp-cli/config.toml`; `--home`, `DISCORD_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `DISCORD_APPLICATION_ID` | endpoint | Yes |  |
| `DISCORD_CHANNEL_ID` | endpoint | Yes |  |
| `DISCORD_GUILD_ID` | endpoint | Yes |  |
| `DISCORD_GUILD_SCHEDULED_EVENT_ID` | endpoint | Yes |  |
| `DISCORD_SKU_ID` | endpoint | Yes |  |
| `DISCORD_BOT_TOKEN` | per_call | Yes | Set to your API credential. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `discord-pp-cli doctor` reports `agentcookie: detected` and `auth-status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `discord-pp-cli doctor` to check credentials
- Verify the environment variable is set: `echo $DISCORD_BOT_TOKEN`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

---

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)

## MCP HTTP safety

`discord-pp-mcp --transport http` listens on `127.0.0.1:7777` by default and accepts only loopback addresses for `--addr`. For remote access, put an authenticated TLS proxy on the same host or in the same network namespace so it can reach the loopback listener. A proxy in a separate container or on another host cannot connect to this address.
