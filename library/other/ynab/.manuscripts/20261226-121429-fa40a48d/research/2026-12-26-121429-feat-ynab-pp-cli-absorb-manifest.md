## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | List/get plans and plan settings | stephendolan/ynab-cli, calebl ynab_list_plans | ynab-pp-cli plans get | typed exit codes, --json, --select |
| 2 | List/get/create accounts, account transactions | stephendolan/ynab-cli, calebl ynab_list_accounts | ynab-pp-cli accounts get | dollars and milliunits |
| 3 | Categories and groups: list/get/create/update, set a category's monthly budget | stephendolan/ynab-cli, oliverames update_month_category | ynab-pp-cli categories get | --json, --select |
| 4 | Payees: list/get/update/delete (new replacement_payee_id), locations, payee transactions | stephendolan/ynab-cli, oliverames | ynab-pp-cli payees get | covers deletePayee added in spec 1.95.0 |
| 5 | Transactions: CRUD, split, bulk update, import, filters by date/type/account/category/payee/month | calebl, oliverames, stephendolan | ynab-pp-cli transactions get | agent-native filters, typed exit codes |
| 6 | Months, money movements, money movement groups | oliverames, spec | ynab-pp-cli months get | --json |
| 7 | Scheduled transactions: list/get/create/update/delete | calebl ynab_manage_scheduled_transaction | ynab-pp-cli scheduled-transactions get | --json |
| 8 | Raw API passthrough | stephendolan/ynab-cli | ynab-pp-cli api | --dry-run |
| 9 | Auth set-token, status, logout with YNAB_API_TOKEN | calebl, oliverames | ynab-pp-cli auth status | canonical env var YNAB_API_TOKEN |
| 10 | Built-in MCP server, writes off by default where possible | calebl (YNAB_READ_ONLY), oliverames (YNAB_ALLOW_WRITES) | (behavior in ynab-pp-cli doctor) ynab-pp-mcp binary, typed tools working without tenant gate error | same Cobra tree as MCP tools |
| 11 | (dropped for this reprint) Local SQLite mirror with delta sync | none of the incumbents | not built: the generator cannot sync YNAB's {"data": ...} wrapped list responses; recorded as a retro finding | n/a |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Category spending report (split-aware, date range, --by month, --group-by payee) | categories spending | hand-code | Totals per category from per-month category activity (split-aware) over a date range, live; replaces pulling ~3,600 transactions per year | Use this command for category (or payee-grouped) spending totals over a date range. Do NOT use it for one payee's history; use 'payees profile' instead. |
| 2 | Export balances (ProjectionLab-shaped) | export balances | hand-code | Maps YNAB account type and on/off-budget into ProjectionLab's schema; live read bypassing the cache | none |
| 3 | Reconciliation helper | accounts reconcile | hand-code | Diffs cleared total against a statement balance over full history (since 2000-01-01) and ranks suspect transactions | Use this command to diff an account against a bank statement balance. Do NOT use it to work the unapproved or uncategorized queue; use 'transactions triage' instead. |
| 4 | Payee spend profile | payees profile | hand-code | Monthly spend, average size and typical categories for one payee, live read | Use this command for one payee's spend pattern over time. Do NOT use it for category totals across payees; use 'categories spending' instead. |
| 5 | Default plan setting | plans use | hand-code | Stores a validated default plan id so novel commands stop relying on --plan last-used | none |
| 6 | Transaction triage queue | transactions triage | hand-code | Lists unapproved and uncategorized rows by account with each payee's most frequent prior category, live | Use this command to work the unapproved or uncategorized queue with suggested categories. Do NOT use it for statement diffs; use 'accounts reconcile' instead. |

Hand-code count: 6 of 6 (categories spending, export balances, accounts reconcile, payees profile, plans use, transactions triage). Three are prior features that must be preserved.
