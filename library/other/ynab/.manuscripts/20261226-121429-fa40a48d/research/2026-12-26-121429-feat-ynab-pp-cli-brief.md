# YNAB CLI Brief (reprint, press 4.36.3)

## API Identity
- Domain: YNAB (You Need A Budget), zero-based envelope budgeting SaaS. REST API, OpenAPI 3.1.1, spec v1.95.0 (prior print used 1.86.0), official spec at `https://api.ynab.com/papi/open_api_spec.yaml` (fetched raw, HTTP 200, saved to `research/ynab-openapi-spec.yaml`).
- Auth: HTTP bearer (`securitySchemes.bearer`, scheme bearer). Personal Access Token in `Authorization: Bearer <token>`. Canonical env var: `YNAB_API_TOKEN` (used by calebl/ynab-mcp-server, an MCP consumer's launch config). `YNAB_API_KEY` (stephendolan/ynab-cli) is the fallback alias. The prior print listed only `PRINTING_PRESS_CLIENT_PROFILE`, which is the gap this reprint closes.
- Users: an MCP consumer (launches `ynab-pp-mcp` over stdio with the token supplied by a secret manager), individual and household budgeters, and AI agents doing read-heavy budget analysis with light writes.
- Data profile: plan (formerly "budget") has accounts, category groups, categories, months (category amounts are month-scoped), transactions, scheduled transactions, payees, payee locations, money movements. Money is milliunits (1/1000 of a currency unit) everywhere.
- Vocabulary: the spec says `plan`/`plan_id`; every competitor and the YNAB UI say budget. Prior print kept `plan` in the surface, and the handoff flags `--plan last-used` as a trap with several plans.
- Homepage: https://www.ynab.com (registry entry, confirmed by the public library manifest).
- Data sources: none, single-service CLI.

## Reachability Risk
- None. Official, maintained REST API; spec moved 1.86.0 to 1.95.0 and the path set is identical (31 paths). Documented limit is 200 requests per hour per token (from wrapper READMEs; re-check against docs when building). A local mirror with delta sync keeps repeat reads off that budget.
- Spec delta 1.86.0 to 1.95.0: one new write operation, `DELETE /plans/{plan_id}/payees/{payee_id}` (`deletePayee`, optional `replacement_payee_id`; transfer and system payees cannot be deleted). The prior spec copy also carried a hand-added `learn no-entities` comment that the official spec does not have; check whether the learn loop still needs that hint.

## Top Workflows
1. Check current-month category balances and overspending before a purchase.
2. Total spending by category over a date range, split-aware. YNAB's Spending Breakdown matches the sum of per-month category `activity`; today an agent must pull about 3,600 transactions a year and handle `subtransactions[]` itself.
3. Reconcile an account against a bank statement (`accounts reconcile`, full history by default).
4. Pull current account balances to feed a net-worth tool (`export balances`).
5. Enter or approve a transaction quickly, with milliunit conversion at the boundary.

## Table Stakes
From stephendolan/ynab-cli (46 stars, active Oct 2026), jeffsawatzky/ynab-cli, drwilliams/ynab-cli, jameskraus/Nab and the MCP servers calebl/ynab-mcp-server (177 stars, active Dec 2026), rgarcia/ynab-mcp-server (101), oliverames/ynab-mcp-server (53, read-only defaults, full API coverage, safe writes):
- Full transaction CRUD with split support and filters (account, category, payee, date, approval state, amount).
- List/get for plans, accounts, categories, payees, payee locations, months, scheduled transactions; update for categories and payees; delete payee (new).
- Assign a category's budgeted amount for a month.
- Transaction search by memo or payee text.
- Raw API passthrough.
- Token auth with env var and a saved-token command.
- MCP server (generated as `ynab-pp-mcp`), with read-only safe defaults where possible, since oliverames sets that bar.
- Whole-currency units at the CLI boundary.

## Data Layer
- Primary entities: accounts, category_groups and categories (month-scoped amounts), payees, payee_locations, transactions (with subtransactions), scheduled_transactions, months, money_movements.
- Sync cursor: YNAB delta sync via `last_knowledge_of_server` request parameter and `server_knowledge` in responses (29 mentions in the spec), on accounts, categories, payees, transactions and months. A `sync` command would also make the currently dead `--max-age` flag real.
- FTS/search: transactions by memo and payee; categories and payees by name.

## Codebase Intelligence
- Source: README review of calebl/ynab-mcp-server, oliverames/ynab-mcp-server and stephendolan/ynab-cli, plus the prior print's research and patch records.
- Auth: bearer token, `YNAB_API_TOKEN`.
- Data model: responses wrap payloads in `{"data": {...}}`; the prior hand patch unwrapped this at the display layer before `--select` and `--compact`. Check whether 4.36.3 handles it natively.
- Rate limiting: 200 requests per hour per token.
- Prior patches to stay aware of: live-read novel commands bypass the 5-minute response cache; `accounts reconcile` passes `2000-01-01` because the transactions endpoint defaults `since_date` to one year back; only read-only methods retry after ambiguous failures; a rolled-back batch upsert reports zero stored rows; typed exit codes "0,2" on learnings, playbook, workflow and profile parents.

## User Vision
- Verbatim reason: published under press 4.30.2; the generator has since fixed the MCP tenant gate (cli-printing-press#4171, every typed MCP tool fails with "MCP tenant gate is not configured") and the dead `--max-age` flag is still emitted.
- The consumer is a local agent tool, launching `ynab-pp-mcp` over stdio with the token supplied by a secret manager. It must keep `user_get`, `plans_get`, `accounts_get`, `export balances`, `accounts reconcile`, `payees profile`.
- Pain points: no command totals spending by category over a date range; novel commands default to `--plan last-used`, a trap with several plans. Keep examples and fixtures free of real budget data.
- Enrichments accepted by the maintainer: MCP surface (transport and tool design), canonical auth env var `YNAB_API_TOKEN`, and a delta-sync decision using `server_knowledge`.

## Source Priority
- Not applicable, single source (official YNAB OpenAPI spec).

## Product Thesis
- Name: `ynab-pp-cli` (binary), `ynab-pp-mcp` (MCP server), branded "YNAB" in prose.
- Why it should exist: competitors cover either reads or writes, and none combine the full spec surface with a local mirror, delta sync, agent-native output, a downstream balance export, split-aware category spending, and a working typed MCP surface for a real consumer.

## Build Priorities
1. Full spec-covered surface (including `deletePayee`) with milliunit conversion at the boundary and the `{"data": ...}` envelope unwrapped for display.
2. Local SQLite mirror with delta `sync` through `server_knowledge`, search, and a live `--max-age`.
3. Novel commands: `export balances`, `accounts reconcile`, `payees profile` (all live reads), plus a split-aware category spending report over a date range and a safe default for plan selection when several plans exist.
4. MCP surface: typed tools that work out of the box (tenant gate fixed), `YNAB_API_TOKEN`, token-efficient tool design.
