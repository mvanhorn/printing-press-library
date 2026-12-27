---
name: pp-ynab
description: "Every YNAB endpoint, plus split-aware category spending, transaction triage, and an MCP server that works out of the box. Trigger phrases: `how much did I spend on groceries`, `reconcile my account`, `what is in my YNAB queue`, `export balances to ProjectionLab`, `use ynab`, `run ynab`."
author: "mikesnowbie"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - ynab-pp-cli
    install:
      - kind: go
        bins: [ynab-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/other/ynab/cmd/ynab-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/other/ynab/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# YNAB — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `ynab-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install ynab --cli-only
   ```
2. Verify: `ynab-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.12 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/other/ynab/cmd/ynab-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

ynab-pp-cli covers the full YNAB API with milliunit-safe output and adds reports the API lacks: categories spending totals a date range the way YNAB's Spending Breakdown does, and transactions triage suggests a category for each unapproved row. ynab-pp-mcp exposes the same commands to agents over stdio.

## When to Use This CLI

Use this CLI for budget reads, category and payee reports, account reconciliation, transaction triage, and balance exports to other finance tools. Every command reads live from the YNAB API, which allows 200 requests per hour per token, so prefer --select and narrow date ranges.

## Anti-triggers

Do not use this CLI for:
- Do not use it to move real money or contact a bank.
- Do not use it for bank-side statements or investment accounts that YNAB does not track.

## Unique Capabilities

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

## Command Reference

**accounts** — The accounts for a plan. Every transaction belongs to an account, and an account is either "on budget", where its activity is categorized and planned, or a tracking account, where only its balance is tracked (see the on_budget flag).

- `ynab-pp-cli accounts create` — Creates a new account
- `ynab-pp-cli accounts get` — Returns all accounts
- `ynab-pp-cli accounts get-by-id` — Returns a single account

**categories** — The categories for a plan, organized into category groups. Category amounts (assigned, activity, available) are specific to a month, and can be read and updated through the month-scoped category endpoints.

- `ynab-pp-cli categories create-category` — Creates a new category
- `ynab-pp-cli categories get` — Returns all categories grouped by category group. Amounts (assigned, activity, available, etc.
- `ynab-pp-cli categories get-category-by-id` — Returns a single category. Amounts (assigned, activity, available, etc.) are specific to the current plan month (UTC).
- `ynab-pp-cli categories update-category` — Update a category

**category-groups** — Manage category groups

- `ynab-pp-cli category-groups create` — Creates a new category group
- `ynab-pp-cli category-groups update` — Update a category group

**money-movement-groups** — Manage money movement groups

- `ynab-pp-cli money-movement-groups <plan_id>` — Returns all money movement groups

**money-movements** — Money movements record money moved between two categories, or between a category and Ready to Assign, within a plan month. Movements performed together as a single action are linked by a money movement group.

- `ynab-pp-cli money-movements <plan_id>` — Returns all money movements

**months** — Each plan contains one or more months, which is where Ready to Assign, Age of Money and category (assigned / activity / available) amounts are available.

- `ynab-pp-cli months get-plan` — Returns all plan months
- `ynab-pp-cli months get-plan-plans` — Returns a single plan month

**payee-locations** — When you enter a transaction and specify a payee on the YNAB mobile apps, the GPS coordinates for that location are stored, with your permission, so that the next time you are in the same place (like the Grocery store) we can pre-populate nearby payees for you!  It’s handy and saves you time. This resource makes these locations available.  Locations will not be available for all payees.

- `ynab-pp-cli payee-locations get` — Returns all payee locations
- `ynab-pp-cli payee-locations get-by-id` — Returns a single payee location

**payees** — The payees for a plan. Transfers between accounts are represented with special transfer payees; a payee with transfer_account_id set is the transfer payee for that account.

- `ynab-pp-cli payees create` — Creates a new payee
- `ynab-pp-cli payees delete` — Deletes a payee.
- `ynab-pp-cli payees get` — Returns all payees
- `ynab-pp-cli payees get-by-id` — Returns a single payee
- `ynab-pp-cli payees update` — Update a payee

**plans** — Plans are the top-level container for your YNAB data; accounts, categories, payees, and transactions all belong to a plan. Most endpoints require a plan_id, which can be obtained from "Get all plans". Alternatively, "last-used" can be used in place of a plan_id to specify the most recently used plan, and "default" can be used if [default plan selection](https://api.ynab.com/#oauth-default-plan) is enabled.

- `ynab-pp-cli plans get` — Returns plans list with summary information
- `ynab-pp-cli plans get-by-id` — Returns a single plan with all related entities. This resource is effectively a full plan export.

**scheduled-transactions** — The scheduled transactions for a plan; upcoming and recurring transactions that have not yet been entered into an account. Each has a frequency along with the first and next dates it will occur (date_first and date_next).

- `ynab-pp-cli scheduled-transactions create` — Creates a single scheduled transaction (a transaction with a future date).
- `ynab-pp-cli scheduled-transactions delete` — Deletes a scheduled transaction
- `ynab-pp-cli scheduled-transactions get` — Returns all scheduled transactions
- `ynab-pp-cli scheduled-transactions get-by-id` — Returns a single scheduled transaction
- `ynab-pp-cli scheduled-transactions update` — Updates a single scheduled transaction

**settings** — Manage settings

- `ynab-pp-cli settings <plan_id>` — Returns settings for a plan

**transactions** — The transactions for a plan. Transaction amounts are specified in [milliunits format](https://api.ynab.com/#formats). Split transactions are represented with subtransactions, and transfers between accounts are represented with transfer payees.

- `ynab-pp-cli transactions create` — Creates a single transaction or multiple transactions.
- `ynab-pp-cli transactions delete` — Deletes a transaction
- `ynab-pp-cli transactions get` — Returns plan transactions, excluding any pending transactions
- `ynab-pp-cli transactions get-by-id` — Returns a single transaction
- `ynab-pp-cli transactions import` — DEPRECATED: This endpoint is no longer needed because YNAB now automatically imports transactions on linked accounts.
- `ynab-pp-cli transactions update` — Updates multiple transactions, by `id` or `import_id`.
- `ynab-pp-cli transactions update-plans` — Updates a single transaction

**user** — The currently authenticated user

- `ynab-pp-cli user` — Returns authenticated user information


**accounts**


- `ynab-pp-cli accounts reconcile` — Diff the cleared-transaction total against a bank statement balance and surface the likely culprits.


**categories**


- `ynab-pp-cli categories spending` — Split-aware spending totals by category over a date range, with an optional monthly trend or payee grouping.


**export**


- `ynab-pp-cli export balances` — One-shot export of current account balances reshaped into ProjectionLab's import schema.


**payees**


- `ynab-pp-cli payees profile` — Monthly spend, average transaction size and typical categories for one payee.


**plans**


- `ynab-pp-cli plans use` — Store a validated default plan so commands stop guessing with last-used when you have several plans.


**transactions**


- `ynab-pp-cli transactions triage` — Unapproved and uncategorized transactions grouped by account, each with the payee's most frequent prior category.




### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
ynab-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching runnable command. Curated features and promoted commands keep their descriptions as ranking boosts, and an exact command path or name outranks a fuzzy match. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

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

## Auth Setup

YNAB uses a personal access token sent as a bearer token. Set YNAB_API_TOKEN in the environment (for example through 1Password with op run) and run ynab-pp-cli doctor.

Run `ynab-pp-cli doctor` to verify setup.

## Agent Mode

Add `--agent` to any command. Expands to: `--json --compact --no-input --no-color`.

Global format flags share one contract on promoted, novel, and `--deliver` paths:

- `--json` — one JSON document on stdout
- `--compact` — keep identity/status/timestamp fields; does not change the document vs stream shape
- `--csv` / `--plain` — tabular rows (collection envelopes unwrap to the row array). `--csv` prefixes `'` on a cell or header key that starts with `=`, `+`, `-`, `@`, tab, CR, or LF (fullwidth `＝＋－＠` too) so a spreadsheet does not run it as a formula; a plain signed number such as `-5` or `+2.5e3` is unchanged.
- `--quiet` — one identity value per row, no envelope

- **Pipeable** — JSON on stdout, errors on stderr
- **Filterable** — `--select` keeps a subset of fields. Dotted paths descend into nested structures; arrays traverse element-wise. Critical for keeping context small on verbose APIs:

  ```bash
  ynab-pp-cli accounts get example-plan-id --agent --select accounts.name,accounts.type
  ```
- **Previewable** — `--dry-run` shows the request without sending. A completed dry run exits 0 with `"success": true` and `"dry_run": true` and no HTTP `status`; validation failures still exit non-zero with `"success": false`.
- **Non-interactive** — never prompts, every input is a flag
- **Explicit confirmation** — `--agent` does not imply `--yes`; pass `--yes` separately only after the target, arguments, and side effects are clear
- **Explicit retries** — use `--idempotent` only when an already-existing create should count as success, and use `--ignore-missing` only when a missing delete target should count as success

### Response envelope

Commands that read from the local store or the API wrap output in a provenance envelope:

```json
{
  "meta": {"source": "live" | "local", "synced_at": "...", "reason": "..."},
  "results": <data>
}
```

Parse `.results` for data and `.meta.source` to know whether it's live or local. A human-readable `N results (live)` summary is printed to stderr only when stdout is a terminal AND no machine-format flag (`--json`, `--csv`, `--compact`, `--quiet`, `--plain`, `--select`) is set — piped/agent consumers and explicit-format runs get pure JSON on stdout.

On a single list page, `meta.count` is the response `count` when that field is a non-negative integer, and the collection total otherwise. When the response has both a page-size `count` and a separate total, `meta.count` stays the page size and `meta.total_count` is that total. `meta.total_count` stays unset when the response has only one of them.

## Paths and state

Agents should treat the CLI's path resolver as part of the runtime contract:

- Use `--home <dir>` for one invocation, or set `YNAB_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `YNAB_CONFIG_DIR`, `YNAB_DATA_DIR`, `YNAB_STATE_DIR`, `YNAB_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `YNAB_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains `credentials.toml`, `data.db`, cookies, and auth sidecars. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Stored secrets live in `credentials.toml` under the data dir. Existing legacy `config.toml` secrets are read for compatibility and leave `config.toml` on the first auth write.
- Run `ynab-pp-cli doctor --fail-on warn` to surface path and credential-location warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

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

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `YNAB_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `YNAB_HOME`, or `doctor` will not find credentials left under the former root.

Local data is unencrypted and relies on OS account permissions plus disk encryption. In the default `--data-source auto` mode, `plans get`, `plans get-by-id` and `user` write their result to the SQLite store; endpoint GET responses are cached for five minutes under the cache dir, and the report commands skip that cache. `local-data purge` previews what it would erase (store files, response cache, learn journal) and deletes only with `--yes`; it is not exposed over MCP. `YNAB_NO_LOCAL_DATA=1` disables the response cache and store writes, and turns `auto` reads into live reads; `--data-source local` still reads an existing store, and `YNAB_DATA_SOURCE` sets the `--data-source` default.

## Automatic learning

This CLI journals every invocation and learns from it: `recall` returns stored answers, playbooks, and auto-derived candidates; `teach` records your final answer. Pass the user's question to `ynab-pp-cli recall --agent` before discovery as an argv or MCP argument, never spliced into shell text, and `teach` the answer afterward.

Read [references/automatic-learning.md](references/automatic-learning.md) before you act on a `recall` response, run `teach`, `teach-playbook`, `playbook amend`, or `learnings confirm`/`reject`, or answer a question about this CLI's learnings. It holds the recall envelope, the decision tree, warning meanings, the teach and playbook contracts, and PII rules. If the file is missing, `ynab-pp-cli agent-context` carries the core rules under `learn_protocol`.

Disable with `--no-learn` on one command or `YNAB_NO_LEARN=true` for the environment.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
ynab-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
ynab-pp-cli feedback --stdin < notes.txt
ynab-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `YNAB_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `YNAB_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

Write what *surprised* you, not a bug report. Short, specific, one line: that is the part that compounds.

## Output Delivery

Every command accepts `--deliver <sink>`. The output goes to the named sink in addition to (or instead of) stdout, so agents can route command results without hand-piping. Three sinks are supported:

| Sink | Effect |
|------|--------|
| `stdout` | Default; write to stdout only |
| `file:<path>` | Atomically write output to `<path>` as a private 0600 file (exclusive randomly named temp in the destination directory, then rename; a planted symlink is not followed). Binary-response commands write decoded payload bytes (not the base64 JSON envelope) and print a small JSON receipt on stdout; `--json`/`--csv` do not refuse when this sink is set. |
| `webhook:<url>` | POST the output body to the URL (`application/json`). Redirects are not followed; a 3xx response fails the delivery and the body is not sent to the `Location`. |

Unknown schemes are refused with a structured error naming the supported set. Webhook failures, including redirects, return non-zero and log the URL and HTTP status on stderr.

## Named Profiles

A profile is a saved set of flag values, reused across invocations. Use it when a scheduled or recurring agent reuses the same saved flags while providing different input each run.

```
ynab-pp-cli profile save briefing --json
ynab-pp-cli --profile briefing accounts get example-plan-id
ynab-pp-cli profile list --json
ynab-pp-cli profile show briefing
ynab-pp-cli profile delete briefing --yes
```

Explicit flags always win over profile values; profile values win over defaults. `agent-context` lists all available profiles under `available_profiles` so introspecting agents discover them at runtime.

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 2 | Usage error (wrong arguments) |
| 3 | Resource not found |
| 4 | Authentication required |
| 5 | API error (upstream issue) |
| 6 | Partial failure |
| 7 | Rate limited (wait and retry) |
| 10 | Config error |

## Argument Parsing

Parse `$ARGUMENTS`:

1. **Empty, `help`, or `--help`** → show `ynab-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/other/ynab/cmd/ynab-pp-mcp@latest
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add ynab-pp-mcp -- ynab-pp-mcp
   ```
3. Verify: `claude mcp list`

For a remote host, `ynab-pp-mcp --transport http` requires `YNAB_MCP_HTTP_TOKEN` set to at least 32 characters (callers send `Authorization: Bearer <token>`; `openssl rand -hex 32` prints 64 hex characters and meets that minimum), binds `127.0.0.1:7777` by default, and needs `--tls-cert`/`--tls-key` for any non-loopback `--addr`. Requests with no `Origin` header are accepted. Loopback origins are accepted; any other `Origin` is refused unless listed in `YNAB_MCP_HTTP_ALLOWED_ORIGINS` (comma-separated `scheme://host[:port]` values). Behind a same-machine reverse proxy (Tailscale Funnel, cloudflared), list its public hostnames in `YNAB_MCP_HTTP_ALLOWED_HOSTS` (comma-separated bare hostnames) or every proxied request gets `403 invalid Host header`. `YNAB_MCP_READ_ONLY=1` drops mirrored write commands (local-write commands that only touch the CLI's own learn store stay) and makes the raw execute tool refuse state-changing calls.

## Direct Use

1. Check if installed: `which ynab-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   ynab-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `ynab-pp-cli <command> --help`.
