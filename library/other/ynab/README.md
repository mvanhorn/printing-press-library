# YNAB CLI

**Every YNAB endpoint, plus split-aware category spending, transaction triage, and an MCP server that works out of the box.**

ynab-pp-cli covers the full YNAB API with milliunit-safe output and adds reports the API lacks: categories spending totals a date range the way YNAB's Spending Breakdown does, and transactions triage suggests a category for each unapproved row. ynab-pp-mcp exposes the same commands to agents over stdio.

## Install

The recommended path installs both the `ynab-pp-cli` binary and the `pp-ynab` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install ynab
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install ynab --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install ynab --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install ynab --agent claude-code
npx -y @mvanhorn/printing-press-library install ynab --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.12 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/other/ynab/cmd/ynab-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/ynab-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install ynab --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-ynab --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-ynab --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install ynab --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/ynab-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `YNAB_API_TOKEN` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/other/ynab/cmd/ynab-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "ynab": {
      "command": "ynab-pp-mcp",
      "env": {
        "YNAB_API_TOKEN": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`ynab-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `YNAB_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `YNAB_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers. A reverse proxy on the same machine (Tailscale Funnel, cloudflared) forwards its public `Host` to the loopback listener; list those hostnames in `YNAB_MCP_HTTP_ALLOWED_HOSTS` (comma-separated bare hostnames, no scheme or port) or every proxied request gets `403 invalid Host header`. Loopback hosts are always accepted.

```bash
export YNAB_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
ynab-pp-mcp --transport http
```

Set `YNAB_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

YNAB uses a personal access token sent as a bearer token. Set YNAB_API_TOKEN in the environment (for example through 1Password with op run) and run ynab-pp-cli doctor.

## Quick Start

```bash
# Verify-safe first step that needs no credentials.
ynab-pp-cli doctor --dry-run

# List your plans to find the plan id.
ynab-pp-cli plans get --agent

# Store a default plan so later commands do not rely on last-used.
ynab-pp-cli plans use example-plan-id

# Total spending by category for a window, split-aware, read from YNAB's per-month category activity.
ynab-pp-cli categories spending --since 2026-01-01 --until 2026-03-31 --agent

```

## Unique Features

### Reports the API lacks
- **`categories spending`** — Split-aware spending totals by category over a date range, with an optional monthly trend or payee grouping.

  _Reach for this instead of pulling a year of transactions when you need spending by category for a window._

  ```bash
  ynab-pp-cli categories spending --since 2026-01-01 --until 2026-03-31 --by month --agent
  ```
- **`payees profile`** — Monthly spend, average transaction size and typical categories for one payee.

  _Use this to understand one recurring payee's pattern instead of scanning raw rows._

  ```bash
  ynab-pp-cli payees profile example-payee-id --period 6m --agent
  ```
- **`transactions triage`** — Unapproved and uncategorized transactions grouped by account, each with the payee's most frequent prior category.

  _Use this to clear the import queue with a suggested category for each row._

  ```bash
  ynab-pp-cli transactions triage --agent
  ```

### Agent-native plumbing
- **`export balances`** — One-shot export of current account balances reshaped into ProjectionLab's import schema.

  _Use this to feed a net-worth projection tool without a hand-maintained mapping script._

  ```bash
  ynab-pp-cli export balances --format projectionlab --agent
  ```
- **`accounts reconcile`** — Diff the cleared-transaction total against a bank statement balance and surface the likely culprits.

  _Use this each statement cycle instead of scanning the register by eye._

  ```bash
  ynab-pp-cli accounts reconcile example-account-id --statement-balance 1042.17 --agent
  ```
- **`plans use`** — Store a validated default plan so commands stop guessing with last-used when you have several plans.

  _Run this once so every later command targets the right plan._

  ```bash
  ynab-pp-cli plans use example-plan-id
  ```

## Recipes

### Spending by category for a quarter

```bash
ynab-pp-cli categories spending --since 2026-01-01 --until 2026-03-31 --by month --agent --select rows.key,rows.spent,total_spent
```

Narrow the output to names and totals to save context.

### Clear the import queue

```bash
ynab-pp-cli transactions triage --agent
```

Shows unapproved and uncategorized rows with a suggested category from history.

### Statement reconciliation

```bash
ynab-pp-cli accounts reconcile example-account-id --statement-balance 1042.17 --agent
```

Finds the transactions most likely behind a mismatch.

## Usage

Run `ynab-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `YNAB_CONFIG_DIR`, `YNAB_DATA_DIR`, `YNAB_STATE_DIR`, or `YNAB_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `YNAB_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export YNAB_HOME=/srv/ynab
ynab-pp-cli doctor
```

Under `YNAB_HOME=/srv/ynab`, the four dirs resolve to `/srv/ynab/config`, `/srv/ynab/data`, `/srv/ynab/state`, and `/srv/ynab/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:YNAB_HOME = "C:\srv\ynab"
ynab-pp-cli doctor
```

Under `$env:YNAB_HOME = "C:\srv\ynab"`, the four dirs resolve to `C:\srv\ynab\config`, `C:\srv\ynab\data`, `C:\srv\ynab\state`, and `C:\srv\ynab\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "ynab": {
      "command": "ynab-pp-mcp",
      "env": {
        "YNAB_HOME": "/srv/ynab"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `YNAB_DATA_DIR` overrides an explicit `--home` for that kind. Use `YNAB_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `YNAB_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `ynab-pp-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Some reads are saved locally: in the default `--data-source auto` mode, `plans get`, `plans get-by-id` and `user` also write their result to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. Endpoint GET responses are cached for five minutes under `http/` in the cache directory; the report commands skip that cache. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `ynab-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `ynab-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `YNAB_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), and nothing new is written to the store. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `YNAB_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### accounts

The accounts for a plan. Every transaction belongs to an account, and an account is either "on budget", where its activity is categorized and planned, or a tracking account, where only its balance is tracked (see the on_budget flag).

- **`ynab-pp-cli accounts create`** - Creates a new account
- **`ynab-pp-cli accounts get`** - Returns all accounts
- **`ynab-pp-cli accounts get-by-id`** - Returns a single account

### categories

The categories for a plan, organized into category groups. Category amounts (assigned, activity, available) are specific to a month, and can be read and updated through the month-scoped category endpoints.

- **`ynab-pp-cli categories create-category`** - Creates a new category
- **`ynab-pp-cli categories get`** - Returns all categories grouped by category group.  Amounts (assigned, activity, available, etc.) are specific to the current plan month (UTC).
- **`ynab-pp-cli categories get-category-by-id`** - Returns a single category.  Amounts (assigned, activity, available, etc.) are specific to the current plan month (UTC).
- **`ynab-pp-cli categories update-category`** - Update a category

### category-groups

Manage category groups

- **`ynab-pp-cli category-groups create`** - Creates a new category group
- **`ynab-pp-cli category-groups update`** - Update a category group

### money-movement-groups

Manage money movement groups

- **`ynab-pp-cli money-movement-groups <plan_id>`** - Returns all money movement groups

### money-movements

Money movements record money moved between two categories, or between a category and Ready to Assign, within a plan month. Movements performed together as a single action are linked by a money movement group.

- **`ynab-pp-cli money-movements <plan_id>`** - Returns all money movements

### months

Each plan contains one or more months, which is where Ready to Assign, Age of Money and category (assigned / activity / available) amounts are available.

- **`ynab-pp-cli months get-plan`** - Returns all plan months
- **`ynab-pp-cli months get-plan-plans`** - Returns a single plan month

### payee-locations

When you enter a transaction and specify a payee on the YNAB mobile apps, the GPS coordinates for that location are stored, with your permission, so that the next time you are in the same place (like the Grocery store) we can pre-populate nearby payees for you!  It’s handy and saves you time. This resource makes these locations available.  Locations will not be available for all payees.

- **`ynab-pp-cli payee-locations get`** - Returns all payee locations
- **`ynab-pp-cli payee-locations get-by-id`** - Returns a single payee location

### payees

The payees for a plan. Transfers between accounts are represented with special transfer payees; a payee with transfer_account_id set is the transfer payee for that account.

- **`ynab-pp-cli payees create`** - Creates a new payee
- **`ynab-pp-cli payees delete`** - Deletes a payee.  Its transactions, scheduled transactions, rename rules and locations move to the replacement payee, or, without one, are left with no payee and its rename rules and locations are deleted.  Transfer payees and the Starting Balance and balance adjustment payees cannot be deleted.
- **`ynab-pp-cli payees get`** - Returns all payees
- **`ynab-pp-cli payees get-by-id`** - Returns a single payee
- **`ynab-pp-cli payees update`** - Update a payee

### plans

Plans are the top-level container for your YNAB data; accounts, categories, payees, and transactions all belong to a plan. Most endpoints require a plan_id, which can be obtained from "Get all plans". Alternatively, "last-used" can be used in place of a plan_id to specify the most recently used plan, and "default" can be used if [default plan selection](https://api.ynab.com/#oauth-default-plan) is enabled.

- **`ynab-pp-cli plans get`** - Returns plans list with summary information
- **`ynab-pp-cli plans get-by-id`** - Returns a single plan with all related entities.  This resource is effectively a full plan export.

### scheduled-transactions

The scheduled transactions for a plan; upcoming and recurring transactions that have not yet been entered into an account. Each has a frequency along with the first and next dates it will occur (date_first and date_next).

- **`ynab-pp-cli scheduled-transactions create`** - Creates a single scheduled transaction (a transaction with a future date).
- **`ynab-pp-cli scheduled-transactions delete`** - Deletes a scheduled transaction
- **`ynab-pp-cli scheduled-transactions get`** - Returns all scheduled transactions
- **`ynab-pp-cli scheduled-transactions get-by-id`** - Returns a single scheduled transaction
- **`ynab-pp-cli scheduled-transactions update`** - Updates a single scheduled transaction

### settings

Manage settings

- **`ynab-pp-cli settings <plan_id>`** - Returns settings for a plan

### transactions

The transactions for a plan. Transaction amounts are specified in [milliunits format](https://api.ynab.com/#formats). Split transactions are represented with subtransactions, and transfers between accounts are represented with transfer payees.

- **`ynab-pp-cli transactions create`** - Creates a single transaction or multiple transactions.  If you provide a body containing a `transaction` object, a single transaction will be created and if you provide a body containing a `transactions` array, multiple transactions will be created.  Scheduled transactions (transactions with a future date) cannot be created on this endpoint.
- **`ynab-pp-cli transactions delete`** - Deletes a transaction
- **`ynab-pp-cli transactions get`** - Returns plan transactions, excluding any pending transactions
- **`ynab-pp-cli transactions get-by-id`** - Returns a single transaction
- **`ynab-pp-cli transactions import`** - DEPRECATED: This endpoint is no longer needed because YNAB now automatically imports transactions on linked accounts.  Requests are still accepted for backwards compatibility but no import is performed and the response will always contain an empty list of transaction ids.
- **`ynab-pp-cli transactions update`** - Updates multiple transactions, by `id` or `import_id`.
- **`ynab-pp-cli transactions update-plans`** - Updates a single transaction

### user

The currently authenticated user

- **`ynab-pp-cli user`** - Returns authenticated user information


### accounts


- **`ynab-pp-cli accounts reconcile`** - Diff the cleared-transaction total against a bank statement balance and surface the likely culprits.


### categories


- **`ynab-pp-cli categories spending`** - Split-aware spending totals by category over a date range, with an optional monthly trend or payee grouping.


### export


- **`ynab-pp-cli export balances`** - One-shot export of current account balances reshaped into ProjectionLab's import schema.


### payees


- **`ynab-pp-cli payees profile`** - Monthly spend, average transaction size and typical categories for one payee.


### plans


- **`ynab-pp-cli plans use`** - Store a validated default plan so commands stop guessing with last-used when you have several plans.


### transactions


- **`ynab-pp-cli transactions triage`** - Unapproved and uncategorized transactions grouped by account, each with the payee's most frequent prior category.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`ynab-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`ynab-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`ynab-pp-cli learnings list`** - Inspect taught rows
- **`ynab-pp-cli learnings forget <query>`** - Undo a teach
- **`ynab-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`ynab-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`ynab-pp-cli teach-pattern`** - Install a query/resource template up front
- **`ynab-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `YNAB_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `ynab-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
ynab-pp-cli accounts get example-plan-id

# JSON for scripting and agents
ynab-pp-cli accounts get example-plan-id --json
# Filter to specific fields
ynab-pp-cli accounts get example-plan-id --json --select accounts.name,accounts.type

# Dry run — show the request without sending
ynab-pp-cli accounts get example-plan-id --dry-run

# Agent mode — JSON + compact + no prompts in one flag
ynab-pp-cli accounts get example-plan-id --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit retries** - add `--idempotent` to create retries and add `--ignore-missing` to delete retries when a no-op success is acceptable
- **Explicit confirmation** - `--agent` does not imply `--yes`; pass `--yes` separately only after the target, arguments, and side effects are clear
- **Piped input** - write commands can accept structured input when their help lists `--stdin`
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `6` partial failure, `7` rate limited, `10` config error.

## Health Check

```bash
ynab-pp-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `ynab-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/ynab-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\ynab-pp-cli\config.toml` on Windows; `--home`, `YNAB_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `YNAB_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `YNAB_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `YNAB_API_TOKEN` | per_call | Yes | Set to your API credential. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `ynab-pp-cli doctor` reports `agentcookie: detected` and `auth-status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `ynab-pp-cli doctor` to check credentials
- Verify the environment variable is set: `echo $YNAB_API_TOKEN`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the matching `get` command (for example `ynab-pp-cli plans get`) to see available items

### API-specific
- **401 Unauthorized** — Check that YNAB_API_TOKEN is set and valid, then run ynab-pp-cli doctor.
- **429 Too Many Requests** — YNAB allows 200 requests per hour per token; narrow the date range, use --select, and prefer categories spending over pulling raw transactions.
- **Command acts on the wrong plan** — Run ynab-pp-cli plans use <plan-id> to store a default plan.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**calebl/ynab-mcp-server**](https://github.com/calebl/ynab-mcp-server) — TypeScript (177 stars)
- [**rgarcia/ynab-mcp-server**](https://github.com/rgarcia/ynab-mcp-server) — TypeScript (101 stars)
- [**oliverames/ynab-mcp-server**](https://github.com/oliverames/ynab-mcp-server) — TypeScript (53 stars)
- [**stephendolan/ynab-cli**](https://github.com/stephendolan/ynab-cli) — TypeScript (46 stars)

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
