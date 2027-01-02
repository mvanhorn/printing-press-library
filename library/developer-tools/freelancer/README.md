# Freelancer.com CLI

**Read Freelancer.com from the command line: fresh postings, one posting in full, and how its bids arrived. Read only, no account.**

A read-only CLI and MCP server over the public Freelancer.com REST API. It finds postings as they appear, applies a pass rule in one call, shows bid timing on a posting and keeps a local SQLite copy for offline search. It sends GET requests only and needs no sign-in or token.

Learn more at [Freelancer.com](https://www.freelancer.com).

Created by [@fellowship-dev](https://github.com/fellowship-dev) (fellowship-dev).

## Install

The recommended path installs both the `freelancer-pp-cli` binary and the `pp-freelancer` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install freelancer
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install freelancer --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install freelancer --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install freelancer --agent claude-code
npx -y @mvanhorn/printing-press-library install freelancer --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.12 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/freelancer/cmd/freelancer-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/freelancer-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install freelancer --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-freelancer --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-freelancer --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install freelancer --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/freelancer-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/freelancer/cmd/freelancer-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "freelancer": {
      "command": "freelancer-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`freelancer-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `FREELANCER_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `FREELANCER_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers. A reverse proxy on the same machine (Tailscale Funnel, cloudflared) forwards its public `Host` to the loopback listener; list those hostnames in `FREELANCER_MCP_HTTP_ALLOWED_HOSTS` (comma-separated bare hostnames, no scheme or port) or every proxied request gets `403 invalid Host header`. Loopback hosts are always accepted.

```bash
export FREELANCER_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
freelancer-pp-mcp --transport http
```

Set `FREELANCER_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Read only

- No command bids, messages, posts a project or changes an account. The spec holds `GET` paths only.
- Every API client, in the CLI and in the MCP server, is wrapped in a transport that refuses any request that is not `GET` or `HEAD` before a connection is opened (`internal/cli/readonly.go`, tested in `internal/cli/readonly_test.go`).
- It does not sign in and stores no Freelancer credential.
- Two optional generator features can send your own output to a place you name: `--deliver webhook:<url>` and `feedback` with an endpoint you configure. Neither talks to Freelancer and neither is on by default.

## Terms

This is an unofficial tool, not affiliated with or endorsed by Freelancer. Your use of Freelancer's API and data is governed by [Freelancer's terms](https://www.freelancer.com/about/terms) and the [API terms](https://developers.freelancer.com). Keep within the rate limit the API reports in its response headers (200 calls a minute and 1,000 an hour when this was written).

## Authentication

No credential is needed. Every endpoint in this CLI answers without a token; endpoints that need one are left out.

## Quick Start

```bash
# Postings from the last hour, newest first
freelancer-pp-cli fresh --minutes 60 --json

# One posting in full
freelancer-pp-cli project 40883604 --json

# Its bids and how fast they arrived
freelancer-pp-cli bids 40883604 --json

```

## Unique Features

### Reading the board as it moves
- **`fresh`** — List postings from the last N minutes, newest first, with age, bid count, average bid, budget and employer details, and keep only those that pass a rule: project type, budget range in USD, a share of the average bid, payment verified, bid count.

  _Use it to watch the board without a signed-in session; add --explain to see which check each posting failed._

  ```bash
  freelancer-pp-cli fresh --minutes 25 --type fixed --max-budget-usd 750 --payment-verified --json
  ```
- **`find`** — Search active postings by words, skills, language, type and budget with the same filters and output as fresh, without a time window.

  _Use it when the question is about a topic instead of a moment._

  ```bash
  freelancer-pp-cli find --query "wordpress" --type fixed --limit 5 --json
  ```
- **`project`** — Show one posting with its description, budget, bid count and average, the employer's country, reviews and payment verification, and whether only Preferred Freelancers may bid.

  _Use it to read a posting found by fresh or find before deciding anything._

  ```bash
  freelancer-pp-cli project 40883604 --json
  ```
- **`bids`** — List the bids on a posting with amount, minutes after posting and the bidder's reviews, plus average, median, lowest, highest, how many bids came in the first ten minutes and how many are sealed.

  _Use it to see how contested a posting already is._

  ```bash
  freelancer-pp-cli bids 40883604 --json
  ```

## Recipes

### Postings that pass a rule

```bash
freelancer-pp-cli fresh --minutes 25 --type fixed --max-budget-usd 750 --avg-share 0.65 --share-min-usd 60 --share-max-usd 250 --payment-verified --json
```

Only passing postings come back; add --explain to see every posting with the checks it failed.

### Search offline

```bash
freelancer-pp-cli sync && freelancer-pp-cli search "laravel" --data-source local --json
```

Copy open projects and skills into SQLite, then search without the network.

## Usage

Run `freelancer-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `FREELANCER_CONFIG_DIR`, `FREELANCER_DATA_DIR`, `FREELANCER_STATE_DIR`, or `FREELANCER_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `FREELANCER_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export FREELANCER_HOME=/srv/freelancer
freelancer-pp-cli doctor
```

Under `FREELANCER_HOME=/srv/freelancer`, the four dirs resolve to `/srv/freelancer/config`, `/srv/freelancer/data`, `/srv/freelancer/state`, and `/srv/freelancer/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:FREELANCER_HOME = "C:\srv\freelancer"
freelancer-pp-cli doctor
```

Under `$env:FREELANCER_HOME = "C:\srv\freelancer"`, the four dirs resolve to `C:\srv\freelancer\config`, `C:\srv\freelancer\data`, `C:\srv\freelancer\state`, and `C:\srv\freelancer\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "freelancer": {
      "command": "freelancer-pp-mcp",
      "env": {
        "FREELANCER_HOME": "/srv/freelancer"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `FREELANCER_DATA_DIR` overrides an explicit `--home` for that kind. Use `FREELANCER_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `FREELANCER_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `freelancer-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `freelancer-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `freelancer-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `FREELANCER_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `FREELANCER_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### common

Manage common

- **`freelancer-pp-cli common list-countries`** - List countries
- **`freelancer-pp-cli common list-timezones`** - List timezones

### contests

Manage contests

- **`freelancer-pp-cli contests`** - Search contests that are open for entries

### projects

Manage projects

- **`freelancer-pp-cli projects get`** - Get one project with its description, budget, bid statistics and employer
- **`freelancer-pp-cli projects list-bids`** - List the bids placed on a project
- **`freelancer-pp-cli projects list-budgets`** - List the standard budget ranges per currency and project type
- **`freelancer-pp-cli projects list-categories`** - List top-level work categories
- **`freelancer-pp-cli projects list-currencies`** - List currencies with their exchange rate to USD
- **`freelancer-pp-cli projects list-jobs`** - List skills (jobs), optionally by name, id or category
- **`freelancer-pp-cli projects list-reviews`** - List reviews given to users or left on projects
- **`freelancer-pp-cli projects search-active`** - Search projects that are open for bidding
- **`freelancer-pp-cli projects search-jobs`** - Search skills (jobs) by text

### users

Manage users

- **`freelancer-pp-cli users get`** - Get a public user profile
- **`freelancer-pp-cli users get-reputations`** - Get reputation figures for one or more users
- **`freelancer-pp-cli users search-freelancers`** - Search the freelancer directory


### bids


- **`freelancer-pp-cli bids`** - List the bids on a posting with amount, minutes after posting and the bidder's reviews, plus average, median, lowest, highest, how many bids came in the first ten minutes and how many are sealed.


### find


- **`freelancer-pp-cli find`** - Search active postings by words, skills, language, type and budget with the same filters and output as fresh, without a time window.


### fresh


- **`freelancer-pp-cli fresh`** - List postings from the last N minutes, newest first, with age, bid count, average bid, budget and employer details, and keep only those that pass a rule: project type, budget range in USD, a share of the average bid, payment verified, bid count.


### project


- **`freelancer-pp-cli project`** - Show one posting with its description, budget, bid count and average, the employer's country, reviews and payment verification, and whether only Preferred Freelancers may bid.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`freelancer-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`freelancer-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`freelancer-pp-cli learnings list`** - Inspect taught rows
- **`freelancer-pp-cli learnings forget <query>`** - Undo a teach
- **`freelancer-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`freelancer-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`freelancer-pp-cli teach-pattern`** - Install a query/resource template up front
- **`freelancer-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `FREELANCER_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `freelancer-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
freelancer-pp-cli projects get mock-value

# JSON for scripting and agents
freelancer-pp-cli projects get mock-value --json
# Filter to specific fields
freelancer-pp-cli projects get mock-value --json --select result,status

# Dry run — show the request without sending
freelancer-pp-cli projects get mock-value --dry-run

# Agent mode — JSON + compact + no prompts in one flag
freelancer-pp-cli projects get mock-value --agent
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
freelancer-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `freelancer-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/freelancer-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\freelancer-pp-cli\config.toml` on Windows; `--home`, `FREELANCER_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `FREELANCER_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `FREELANCER_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **HTTP 429 or a rate-limit message** — The public API allows about 200 calls a minute and 1,000 an hour. Wait and retry; raise --interval when using fresh --follow.
- **A bid shows amount null** — The bid is sealed. It is counted in sealed_bids and left out of the price statistics.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**freelancer-sdk-python**](https://github.com/freelancer/freelancer-sdk-python) — Python
- [**Freelancer.com website and mobile apps**](https://www.freelancer.com)

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
