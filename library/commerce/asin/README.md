# Asin CLI

**Amazon price tracking from the terminal: good-price verdicts from free history, bulk watchlists with a credit preview, and drops ranked across everything you track.**

Every Asin endpoint as a command, plus verdict to judge a price against its real history, drops to rank the watchlist, watch add and watch set for bulk changes with a cost preview, budget for monthly burn and runway, and offers diff for seller changes. Prices, offers and the watchlist are kept in a local SQLite store for offline search.

Learn more at [Asin](https://www.asin.dev/docs).

Created by [@josselinlbe](https://github.com/josselinlbe) (Josselin).

## Install

The recommended path installs both the `asin-pp-cli` binary and the `pp-asin` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install asin
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install asin --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install asin --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install asin --agent claude-code
npx -y @mvanhorn/printing-press-library install asin --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/commerce/asin/cmd/asin-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/asin-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install asin --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-asin --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-asin --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install asin --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/asin-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `ASIN_API_KEY` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/commerce/asin/cmd/asin-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "asin": {
      "command": "asin-pp-mcp",
      "env": {
        "ASIN_API_KEY": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`asin-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `ASIN_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `ASIN_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export ASIN_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
asin-pp-mcp --transport http
```

Set `ASIN_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Check the install and that ASIN_API_KEY is set
asin-pp-cli doctor

# Plan, credits and free-plan requests left; this call is never counted
asin-pp-cli account

# Find the ASIN of a product (free, 30 searches an hour)
asin-pp-cli amazon --query 'wireless earbuds' --select asin,title,price

# Is today's price good? Uses the free price history
asin-pp-cli verdict B09DFCB66S --marketplace com

# What the watchlist costs per month and how long the credits last
asin-pp-cli budget

```

## Unique Features

### Price judgment
- **`verdict`** — See where today's price sits against its 30, 90 and 365-day low, high and average, with a buy, wait or fair call.

  _Reach for it when asked whether a product is a good price right now; it costs no credit._

  ```bash
  asin-pp-cli verdict B09DFCB66S --marketplace com --agent
  ```
- **`drops`** — Rank every tracked product by how far it dropped, how close it is to its lowest price, and whether it is below target or back in stock.

  _Use it for 'what should I buy this week' across the whole watchlist without spending requests._

  ```bash
  asin-pp-cli drops --near-low 5 --agent
  ```

### Watchlist in bulk
- **`watch add`** — Add a list of ASINs or Amazon links in one go, skipping ones already tracked, with the credit cost shown first.

  _Use it when a user hands over several products to watch; it previews unless --apply, never re-adds a tracked product, and caps spending with --max-credits._

  ```bash
  asin-pp-cli watch add B09DFCB66S B08N5WRWNW --target-rule p10:90d --max-credits 2
  ```
- **`watch set`** — Pause, resume, retarget or change the check interval of many tracked products at once, with the monthly credit change shown first.

  _Use it for bulk watchlist changes instead of one update call per product; it previews unless --apply and reads the selection from the synced local watchlist._

  ```bash
  asin-pp-cli watch set --where paused --resume
  ```

### Cost control
- **`budget`** — Know what the watchlist costs per month, how long the credits last, and what an interval change would save.

  _Use it before adding products or tightening intervals, and when asked about cost or credits._

  ```bash
  asin-pp-cli budget --what-if-interval 1440 --agent
  ```
- **`offers diff`** — See which sellers appeared or left, whether Amazon itself sells, and how the lowest new and used prices moved since the last look.

  _Use it for Buy Box and competitor monitoring; it only spends a credit with --fetch._

  ```bash
  asin-pp-cli offers diff B09DFCB66S --marketplace com --agent
  ```

## Recipes

### Is this a good price?

```bash
asin-pp-cli verdict B09DFCB66S --marketplace com --days 30,90,365
```

Low, high, average and percentile per window from the free history, with a buy/wait/fair call.

### Best drops this week

```bash
asin-pp-cli drops --near-low 5 --sort drop --agent --select asin,title,price,drop_pct
```

Synced watchlist (run 'asin-pp-cli sync --resources products' first) ranked by drop, narrowed to the fields an agent needs.

### Add several products safely

```bash
asin-pp-cli watch add B09DFCB66S B08N5WRWNW --target-rule p10:90d --max-credits 2
```

Previews which products are new or already tracked and the credit cost without spending anything; targets are read from the free history on --apply.

### What changed in the offers

```bash
asin-pp-cli offers diff B09DFCB66S --marketplace com
```

Sellers added or gone, Amazon in or out, and lowest-price moves since the previous stored snapshot, free; the first run only stores a snapshot.

## Usage

Run `asin-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `ASIN_CONFIG_DIR`, `ASIN_DATA_DIR`, `ASIN_STATE_DIR`, or `ASIN_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `ASIN_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export ASIN_HOME=/srv/asin
asin-pp-cli doctor
```

Under `ASIN_HOME=/srv/asin`, the four dirs resolve to `/srv/asin/config`, `/srv/asin/data`, `/srv/asin/state`, and `/srv/asin/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:ASIN_HOME = "C:\srv\asin"
asin-pp-cli doctor
```

Under `$env:ASIN_HOME = "C:\srv\asin"`, the four dirs resolve to `C:\srv\asin\config`, `C:\srv\asin\data`, `C:\srv\asin\state`, and `C:\srv\asin\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "asin": {
      "command": "asin-pp-mcp",
      "env": {
        "ASIN_HOME": "/srv/asin"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `ASIN_DATA_DIR` overrides an explicit `--home` for that kind. Use `ASIN_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `ASIN_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `asin-pp-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `asin-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `asin-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `ASIN_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `ASIN_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### account

Your plan and your credits.

- **`asin-pp-cli account`** - Your plan, the credits left (monthly allowance and packs), how many products you track and the credits they use per month, the credits each alert email costs, the days of history you can read and, on the free plan, the API and MCP requests left this month. Not counted as a request. The free plan includes 200 API and MCP requests a month (UTC) and reads the last 30 days of price history; a plan or a credit pack lifts both limits. The Chrome extension's requests and GET /account (get_account), which says how many are left, aren't counted.

### amazon

Amazon search, to find an ASIN

- **`asin-pp-cli amazon`** - Amazon search results (up to 60, sponsored included), to find the ASIN of a product. Free, limited to 30 searches per hour.

### history

Free price history of any ASIN

- **`asin-pp-cli history`** - Every price Asin read for an ASIN on a marketplace over the period, whoever tracks it, oldest first, with the lowest, highest and average of those prices. A price the store gave in another currency than the marketplace's isn't part of it. A history of more than 5000 points is thinned evenly, keeping its first and last point. No credit is used and nothing is read from Amazon, so an ASIN nobody tracked yet has an empty history; limited to 600 reads per hour. The free plan reads the last 30 days: history_limited says when the period asked for was cut.

### offers

Who sells a product, and what changed

- **`asin-pp-cli offers diff`** - See which sellers appeared or left, whether Amazon itself sells, and how the lowest new and used prices moved since the last look.
- **`asin-pp-cli offers fetch`** - Reads the offers on Amazon for 1 credit, refunded if it doesn't answer. A read made in the last 3 hours, by anyone, is returned instead, for free (charged: false). The answer is the same as GET /offers.
- **`asin-pp-cli offers get`** - Who sells the product and at what price, as last read, cheapest first, with Amazon's own price and the cheapest new and used offers (used is only known for Amazon's own outlet). Free: this never reads Amazon or spends a credit. When nobody read this product's offers yet, the list is empty and fetched_at is null: POST /offers reads them.

### products

Your watchlist

- **`asin-pp-cli products check product`** - Checks the price on Amazon now, for 1 credit.
- **`asin-pp-cli products delete`** - Removes the product and its price history.
- **`asin-pp-cli products get`** - The product's latest state and every price read of the period, oldest first. The history covers every read of this ASIN on this marketplace, including those made before you added it, so a product added today can come with months of prices; created_at says when you added it. A price the store gave in another currency than the marketplace's isn't part of it. A history of more than 5000 points is thinned evenly, keeping its first and last point. The free plan reads the last 30 days: history_limited says when the period asked for was cut.
- **`asin-pp-cli products list`** - Your watchlist, newest first, with each product's latest state and its recent prices (trend). Filter with asin (and marketplace) to know if a product is tracked, or with filter to get the same lists as the app's tabs.
- **`asin-pp-cli products track`** - Adds an ASIN, an Amazon link or a short link (amzn.to, a.co…) to your watchlist. The first check runs in the background within seconds (checking is true until then): poll GET /products/{id}, or send wait: true to get the answer once it's done (up to 45 seconds). Each price check of a tracked product costs 1 credit; a product checked daily uses about 30 credits a month. Each alert email costs 20 credits on the free plan, 10 with credit packs, 10 on Starter, 3 on Pro, 1 on Business, 10 on a lifetime tier; without enough credits, the alert isn't sent. Without credits the product is added and its first check waits. What Amazon answers shows on the product (last_error), never as an error here. Adding a product you already track returns it unchanged, with status 200.
- **`asin-pp-cli products update`** - Target price, drop alerts, check interval, or pause. Send only what changes. On the free plan, alerts (price drop, back in stock, target price) email for the first 5 products added among the active ones with an alert set; the others stay tracked, without emails (alerts_paused: true), until one of those has its alert turned off or is paused. A plan or a credit pack alerts on every product. alert_on_drop and target_price can be set on any product either way.


### budget


- **`asin-pp-cli budget`** - Know what the watchlist costs per month, how long the credits last, and what an interval change would save.


### drops


- **`asin-pp-cli drops`** - Rank every tracked product by how far it dropped, how close it is to its lowest price, and whether it is below target or back in stock.



### verdict


- **`asin-pp-cli verdict`** - See where today's price sits against its 30, 90 and 365-day low, high and average, with a buy, wait or fair call.


### watch


- **`asin-pp-cli watch add`** - Add a list of ASINs or Amazon links in one go, skipping ones already tracked, with the credit cost shown first.

- **`asin-pp-cli watch set`** - Pause, resume, retarget or change the check interval of many tracked products at once, with the monthly credit change shown first.



### Other commands

- **`asin-pp-cli sync --resources products`** - Copies your watchlist into the local store; `drops`, `watch set --where` and the per-interval detail of `budget` read it.
- **`asin-pp-cli wait <product-id>`** - Waits until a product's check finishes, then prints it.
- **`asin-pp-cli request <path>`** - Calls any Asin API path, such as `/account`.

### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`asin-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`asin-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`asin-pp-cli learnings list`** - Inspect taught rows
- **`asin-pp-cli learnings forget <query>`** - Undo a teach
- **`asin-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`asin-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`asin-pp-cli teach-pattern`** - Install a query/resource template up front
- **`asin-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `ASIN_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `asin-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
asin-pp-cli account

# JSON for scripting and agents
asin-pp-cli account --json
# Filter to specific fields
asin-pp-cli account --json --select alert_credits,api_requests_limit,api_requests_reset_at

# Dry run — show the request without sending
asin-pp-cli account --dry-run

# Agent mode — JSON + compact + no prompts in one flag
asin-pp-cli account --agent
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
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `6` partial failure, `7` rate limited, `10` config error.

## Health Check

```bash
asin-pp-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `asin-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/asin-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\asin-pp-cli\config.toml` on Windows; `--home`, `ASIN_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `ASIN_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `ASIN_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `ASIN_API_KEY` | per_call | Yes | Set to your API credential. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `asin-pp-cli doctor` reports `agentcookie: detected` and `auth-status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `asin-pp-cli doctor` to check credentials
- Verify the environment variable is set: `echo $ASIN_API_KEY`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run `asin-pp-cli products list` to see the product ids you track

### API-specific
- **HTTP 401 unauthorized** — export ASIN_API_KEY=asin_... (create the key at https://www.asin.dev/app)
- **HTTP 429 on search or history** — Search allows 30 calls an hour and history 600; wait, or read stored data with asin-pp-cli drops
- **Free plan request limit reached** — Run asin-pp-cli account (not counted) to see api_requests_reset_at, or add a credit pack
- **Product added but price is empty** — The first check runs in the background: asin-pp-cli wait <product-id>

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**Asin Node CLI (@asindev/cli)**](https://github.com/asindotdev/asin-cli) — TypeScript
- [**Asin MCP server**](https://github.com/asindotdev/asin-mcp) — TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
