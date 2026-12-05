# El Corte Inglés Supermercado CLI

**Tell any agent 'add this to the shopping list' and it lands on your El Corte Inglés supermarket cart or list - resolved to the right product, previewed first.**

Search, cart and shopping-list control for elcorteingles.pt/supermercado from the terminal or MCP. 'products match' resolves loose item names to concrete products, 'lists add-text' and 'cart add-list' write whole lists at once, and 'cart check' tells you if the order is ready. Checkout stays in your browser.

Learn more at [El Corte Inglés Supermercado](https://www.elcorteingles.pt).

Created by [@lamelas](https://github.com/lamelas) (André Lamelas).

## Install

The recommended path installs both the `elcorteingles-supermercado-pp-cli` binary and the `pp-elcorteingles-supermercado` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install elcorteingles-supermercado
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install elcorteingles-supermercado --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install elcorteingles-supermercado --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install elcorteingles-supermercado --agent claude-code
npx -y @mvanhorn/printing-press-library install elcorteingles-supermercado --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/commerce/elcorteingles-supermercado/cmd/elcorteingles-supermercado-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/elcorteingles-supermercado-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install elcorteingles-supermercado --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-elcorteingles-supermercado --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-elcorteingles-supermercado --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install elcorteingles-supermercado --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

The bundle reuses your local browser session — set it up first if you haven't:

```bash
elcorteingles-supermercado-pp-cli auth login --chrome
```

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/elcorteingles-supermercado-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/commerce/elcorteingles-supermercado/cmd/elcorteingles-supermercado-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "elcorteingles-supermercado": {
      "command": "elcorteingles-supermercado-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`elcorteingles-supermercado-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `ELCORTEINGLES_SUPERMERCADO_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `ELCORTEINGLES_SUPERMERCADO_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export ELCORTEINGLES_SUPERMERCADO_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
elcorteingles-supermercado-pp-mcp --transport http
```

Set `ELCORTEINGLES_SUPERMERCADO_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No API key. Log in at elcorteingles.pt in Google Chrome, then run 'auth login --chrome': the CLI reads your session cookies straight from Chrome's cookie store (macOS asks once for Keychain access). If commands start failing with 401/403 or a bot-check error, run it again. Native Chrome import is macOS-only; elsewhere use 'auth login --cookies-file <storage-state.json>'.

## Quick Start

```bash
# Check config and reachability without network calls
elcorteingles-supermercado-pp-cli doctor --dry-run

# Import your logged-in Chrome session
elcorteingles-supermercado-pp-cli auth login --chrome

# See what a loose item name resolves to
elcorteingles-supermercado-pp-cli products match "leite meio gordo"

# Preview adding an item to your shopping list
elcorteingles-supermercado-pp-cli lists add-text "Lista de compras" "azeite" --dry-run

# Readiness report before checking out in the browser
elcorteingles-supermercado-pp-cli cart check

```

## Unique Features

### Agent shopping
- **`products match`** — Turn free text like '2 kg laranjas' into ranked concrete products with reasons and a valid quantity, without touching the cart.

  _Call this before any cart or list write when the user names an item loosely._

  ```bash
  elcorteingles-supermercado-pp-cli products match "leite meio gordo" --agent
  ```
- **`lists add-text`** — Say 'add azeite and leite to the shopping list' and each line lands on your ECI list, with a matched/ambiguous/unmatched report.

  _This is the tool for 'add X to the shopping list' requests._

  ```bash
  elcorteingles-supermercado-pp-cli lists add-text "Lista de compras" "azeite" --dry-run
  ```
- **`cart check`** — One readiness report before checkout: stock at your store, promotions, the free-shipping gap and the earliest delivery slot.

  _Run before telling the user the cart is ready to check out._

  ```bash
  elcorteingles-supermercado-pp-cli cart check --agent
  ```
- **`cart swap`** — Replace an out-of-stock line with the closest in-stock alternative, or with --cheaper a lower price-per-unit one (own brand first).

  _Use when cart check flags a line out of stock or the user wants it cheaper._

  ```bash
  elcorteingles-supermercado-pp-cli cart swap leite --cheaper --dry-run
  ```

### Local state that compounds
- **`usual`** — See and re-add the products you add most often through this CLI, ranked by frequency and recency.

  _Use for 'buy the usual' or 'reorder my regulars'._

  ```bash
  elcorteingles-supermercado-pp-cli usual --limit 10 --agent
  ```
- **`deals`** — Your usual products (from this CLI's add history) that are on promotion now, against the lowest price seen before.

  _Use for 'what's on sale from my usual stuff?'._

  ```bash
  elcorteingles-supermercado-pp-cli deals --limit 20 --agent
  ```

## Recipes

### Add a spoken list to the cart

```bash
elcorteingles-supermercado-pp-cli cart add-list "leite meio gordo\n2 kg laranjas\nazeite" --dry-run
```

Resolves each line, shows what would be added; drop --dry-run to write.

### Shopping list from an agent

```bash
elcorteingles-supermercado-pp-cli lists add-text "Lista de compras" "iogurtes naturais" --agent
```

Adds to the ECI list so it shows on the website and app too.

### Compact cart for agents

```bash
elcorteingles-supermercado-pp-cli cart show --agent --select products.offer.item_offered.is_variant_of.description,products.order_quantity.value,price_specification.total_amount
```

Narrows the large cart payload to names, quantities and total.

### Pre-checkout check

```bash
elcorteingles-supermercado-pp-cli cart check --agent
```

Stock, promotions, free-shipping gap and earliest slot in one call.

## Usage

Run `elcorteingles-supermercado-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `ELCORTEINGLES_SUPERMERCADO_CONFIG_DIR`, `ELCORTEINGLES_SUPERMERCADO_DATA_DIR`, `ELCORTEINGLES_SUPERMERCADO_STATE_DIR`, or `ELCORTEINGLES_SUPERMERCADO_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `ELCORTEINGLES_SUPERMERCADO_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export ELCORTEINGLES_SUPERMERCADO_HOME=/srv/elcorteingles-supermercado
elcorteingles-supermercado-pp-cli doctor
```

Under `ELCORTEINGLES_SUPERMERCADO_HOME=/srv/elcorteingles-supermercado`, the four dirs resolve to `/srv/elcorteingles-supermercado/config`, `/srv/elcorteingles-supermercado/data`, `/srv/elcorteingles-supermercado/state`, and `/srv/elcorteingles-supermercado/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:ELCORTEINGLES_SUPERMERCADO_HOME = "C:\srv\elcorteingles-supermercado"
elcorteingles-supermercado-pp-cli doctor
```

Under `$env:ELCORTEINGLES_SUPERMERCADO_HOME = "C:\srv\elcorteingles-supermercado"`, the four dirs resolve to `C:\srv\elcorteingles-supermercado\config`, `C:\srv\elcorteingles-supermercado\data`, `C:\srv\elcorteingles-supermercado\state`, and `C:\srv\elcorteingles-supermercado\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "elcorteingles-supermercado": {
      "command": "elcorteingles-supermercado-pp-mcp",
      "env": {
        "ELCORTEINGLES_SUPERMERCADO_HOME": "/srv/elcorteingles-supermercado"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `ELCORTEINGLES_SUPERMERCADO_DATA_DIR` overrides an explicit `--home` for that kind. Use `ELCORTEINGLES_SUPERMERCADO_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `ELCORTEINGLES_SUPERMERCADO_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `elcorteingles-supermercado-pp-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `elcorteingles-supermercado-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `elcorteingles-supermercado-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `ELCORTEINGLES_SUPERMERCADO_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `ELCORTEINGLES_SUPERMERCADO_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### cart

Shopping cart: show, add, set, remove, clear, check, swap

- **`elcorteingles-supermercado-pp-cli cart remove`** - Remove one cart line by its line identifier (from 'cart show')
- **`elcorteingles-supermercado-pp-cli cart show`** - Show the current cart: lines, quantities, totals

### delivery

Delivery center and slots

- **`elcorteingles-supermercado-pp-cli delivery`** - Earliest available delivery slot and current delivery center/address

### lists

Favourite / shopping lists (As Minhas Listas)

- **`elcorteingles-supermercado-pp-cli lists create`** - Create a new list (letters, digits and spaces only)
- **`elcorteingles-supermercado-pp-cli lists delete`** - Delete a list (the default list cannot be deleted)
- **`elcorteingles-supermercado-pp-cli lists get`** - Show one list grouped by category, with prices and availability
- **`elcorteingles-supermercado-pp-cli lists list`** - List all your shopping lists with item counts

### orders

Past orders

- **`elcorteingles-supermercado-pp-cli orders get`** - Show items of a previous order
- **`elcorteingles-supermercado-pp-cli orders list`** - List previous orders with date, total and item counts

### products

Find products: search, browse, match free text, suggestions, stock

- **`elcorteingles-supermercado-pp-cli products stock`** - Stock and availability per delivery center for one or more product sales references
- **`elcorteingles-supermercado-pp-cli products suggest`** - Typeahead related search terms for a partial query


### cart


- **`elcorteingles-supermercado-pp-cli cart check`** - One readiness report before checkout: stock at your store, promotions, the free-shipping gap and the earliest delivery slot.

- **`elcorteingles-supermercado-pp-cli cart swap`** - Replace an out-of-stock line with the closest in-stock alternative, or with --cheaper a lower price-per-unit one (own brand first).


### deals


- **`elcorteingles-supermercado-pp-cli deals`** - Your usual products (from this CLI's add history) that are on promotion now, against the lowest price seen before.


### lists


- **`elcorteingles-supermercado-pp-cli lists add-text`** - Say 'add azeite and leite to the shopping list' and each line lands on your ECI list, with a matched/ambiguous/unmatched report.


### products


- **`elcorteingles-supermercado-pp-cli products match`** - Turn free text like '2 kg laranjas' into ranked concrete products with reasons and a valid quantity, without touching the cart.


### usual


- **`elcorteingles-supermercado-pp-cli usual`** - See and re-add the products you add most often through this CLI, ranked by frequency and recency.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`elcorteingles-supermercado-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`elcorteingles-supermercado-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`elcorteingles-supermercado-pp-cli learnings list`** - Inspect taught rows
- **`elcorteingles-supermercado-pp-cli learnings forget <query>`** - Undo a teach
- **`elcorteingles-supermercado-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`elcorteingles-supermercado-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`elcorteingles-supermercado-pp-cli teach-pattern`** - Install a query/resource template up front
- **`elcorteingles-supermercado-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `ELCORTEINGLES_SUPERMERCADO_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `elcorteingles-supermercado-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.


### Shopping writes and search (hand-built)

All writes accept `--dry-run`, which still resolves products but writes nothing.

- **`elcorteingles-supermercado-pp-cli products search <query>`** - Search products (price, unit price, promo)
- **`elcorteingles-supermercado-pp-cli products browse <category-path>`** - List products in a category
- **`elcorteingles-supermercado-pp-cli cart add <product-id|text> [--qty N]`** - Add one product by id or free text
- **`elcorteingles-supermercado-pp-cli cart add-list <lines>`** - Add a free-text list (newline or `;` separated) to the cart
- **`elcorteingles-supermercado-pp-cli cart set <line|name> --qty N`** - Change a line's quantity (0 removes it)
- **`elcorteingles-supermercado-pp-cli cart clear --yes`** - Remove every cart line
- **`elcorteingles-supermercado-pp-cli lists add <list> <product-id>`** - Add a product by id to a list
- **`elcorteingles-supermercado-pp-cli lists remove <list> <item|name>`** - Remove an item from a list
- **`elcorteingles-supermercado-pp-cli lists rename <list> <new-name>`** - Rename a list
- **`elcorteingles-supermercado-pp-cli lists to-cart [list]`** - Add every available list item to the cart


**Spain (elcorteingles.es).** The same commands work on the Spanish supermarket. Point the CLI at it and log in there:

```bash
export ELCORTEINGLES_SUPERMERCADO_BASE_URL=https://www.elcorteingles.es
elcorteingles-supermercado-pp-cli auth login --chrome   # reads .elcorteingles.es cookies
elcorteingles-supermercado-pp-cli products match "6 huevos; 12 leche entera"
```

Keep Portugal and Spain logins apart by giving each its own config with `ELCORTEINGLES_SUPERMERCADO_CONFIG` (credentials are stored next to that file). Some Spanish products are sold in packs (milk comes in packs of 6); `match` and `cart add` convert item counts to packs and say so in `qty_note`.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
elcorteingles-supermercado-pp-cli lists list

# JSON for scripting and agents
elcorteingles-supermercado-pp-cli lists list --json
# Filter to specific fields
elcorteingles-supermercado-pp-cli lists list --json --select identifier,name,scope

# Dry run — show the request without sending
elcorteingles-supermercado-pp-cli lists list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
elcorteingles-supermercado-pp-cli lists list --agent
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
elcorteingles-supermercado-pp-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `elcorteingles-supermercado-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/elcorteingles-supermercado-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\elcorteingles-supermercado-pp-cli\config.toml` on Windows; `--home`, `ELCORTEINGLES_SUPERMERCADO_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `ELCORTEINGLES_SUPERMERCADO_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `ELCORTEINGLES_SUPERMERCADO_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `ECI_SUPERMERCADO_COOKIES` | per_call | Yes | Set to your API credential. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `elcorteingles-supermercado-pp-cli doctor` reports `agentcookie: detected` and `auth-status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `elcorteingles-supermercado-pp-cli doctor` to check credentials
- Verify the environment variable is set: `echo $ECI_SUPERMERCADO_COOKIES`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **403 Access Denied on every command** — Open elcorteingles.pt in Chrome while logged in, then run 'elcorteingles-supermercado-pp-cli auth login --chrome'
- **Keychain prompt every run** — Click 'Always Allow' for 'Chrome Safe Storage' in the macOS prompt
- **'O nome da lista não é válido' when creating a list** — Use only letters, digits and spaces in list names (no hyphens)
- **Cannot delete a list (409)** — The default list cannot be deleted; rename it with 'lists rename' instead

## Discovery Signals

This CLI was generated with browser-captured traffic analysis.
- Target observed: https://www.elcorteingles.pt/supermercado/
- Capture coverage: 11 API entries from 13 total network entries
- Reachability: standard_http (65% confidence)
- Protocols: rest_json (75% confidence), html_scrape (55% confidence)
- Auth signals: chrome_mcp_session
- Candidate command ideas: create_add_to_cart — Derived from observed POST /api/food-firefly/add-to-cart/ traffic.; delete_delete_from_cart — Derived from observed DELETE /api/food-firefly/delete-from-cart/ traffic.; list_get_cart — Derived from observed GET /api/food-firefly/get-cart/ traffic.; list_get_first_delivery_slot — Derived from observed GET /api/food-firefly/get-first-delivery-slot/ traffic.; list_get_previous_orders — Derived from observed GET /api/food-firefly/get-previous-orders traffic.; list_supermarketPortugal — Derived from observed GET /api/food-firefly/get-lists/supermarketPortugal traffic.; list_supermercado — Derived from observed GET /api/food-firefly/typeahead_related_terms/supermercado/ traffic.; update_update_from_cart — Derived from observed PATCH /api/food-firefly/update-from-cart/ traffic.

Warnings from discovery:
- error_status_cluster: Endpoint cluster only observed error HTTP statuses.

---

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**mcp-picnic**](https://github.com/ivo-toby/mcp-picnic) — TypeScript
- [**mcp-instacart**](https://github.com/markswendsen-code/mcp-instacart) — TypeScript
- [**kroger-mcp**](https://github.com/CupOfOwls/kroger-mcp) — Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
