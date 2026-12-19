# Coingecko CLI

CoinGecko public API for cryptocurrency data. Free tier, no API key required for basic endpoints.

Learn more at [Coingecko](https://www.coingecko.com).

Created by [@hnshah](https://github.com/hnshah) (Hiten Shah).
Contributors: [@cathrynlavery](https://github.com/cathrynlavery) (Cathryn Lavery).

## Install

The recommended path installs both the `coingecko-pp-cli` binary and the `pp-coingecko` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install coingecko
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install coingecko --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install coingecko --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install coingecko --agent claude-code
npx -y @mvanhorn/printing-press-library install coingecko --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.6 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/payments/coingecko/cmd/coingecko-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/coingecko-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install coingecko --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-coingecko --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-coingecko --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw

Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install coingecko --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Quick Start

### 1. Install

See [Install](#install) above.

### 2. Verify Setup

```bash
coingecko-pp-cli doctor
```

This checks your configuration.

### 3. Try Your First Command

```bash
coingecko-pp-cli coins list
```

## Usage

Run `coingecko-pp-cli --help` for the full command reference and flag list.

## Commands

### coins

Manage coins

- **`coingecko-pp-cli coins detail`** - Get current data for a coin
- **`coingecko-pp-cli coins list`** - List all coins with id, symbol, and name
- **`coingecko-pp-cli coins markets`** - List coins with market data

### global

Manage global

- **`coingecko-pp-cli global global`** - Get global crypto market data

### ping

Manage ping

- **`coingecko-pp-cli ping ping`** - Check API server status

### search

Manage search

- **`coingecko-pp-cli search search`** - Search coins, categories, exchanges
- **`coingecko-pp-cli coingecko-search-2`** - Get trending coins

### simple

Manage simple

- **`coingecko-pp-cli simple price`** - Get price of coins
- **`coingecko-pp-cli simple supported-vs-currencies`** - List supported vs currencies

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
coingecko-pp-cli coins list

# JSON for scripting and agents
coingecko-pp-cli coins list --json

# Filter to specific fields
coingecko-pp-cli coins list --json --select id,name,status

# Dry run — show the request without sending
coingecko-pp-cli coins list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
coingecko-pp-cli coins list --agent
```

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select id,name` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited, `10` config error.

## Use as MCP Server

This CLI ships a companion MCP server for use with Claude Desktop, Cursor, and other MCP-compatible tools.

### Claude Code

```bash
claude mcp add coingecko coingecko-pp-mcp
```

### Claude Desktop

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "coingecko": {
      "command": "coingecko-pp-mcp"
    }
  }
}
```

## Health Check

```bash
coingecko-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Config file: `~/.config/coingecko-pp-cli/config.toml`

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

## HTTP Transport

This CLI uses Chrome-compatible HTTP transport for browser-facing endpoints. It does not require a resident browser process for normal API calls.

---

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
