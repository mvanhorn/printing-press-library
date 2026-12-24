# U.S. Treasury Fiscal Data CLI

**Every U.S. Treasury Fiscal Data table as a command, plus answers like debt change, debt-limit headroom and FX as-of rates.**

Query national debt to the penny, exchange rates, interest rates, the Daily and Monthly Treasury Statements and the rest of the Fiscal Data catalog with the API's own filter, sort, fields and paging syntax. Intent commands such as debt change, debt limit, fx rate and deficit ytd handle the date snapping, string-number parsing and table quirks for you, and catalog fields shows valid field names before you filter.

## Install

The recommended path installs both the `us-treasury-fiscaldata-pp-cli` binary and the `pp-us-treasury-fiscaldata` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install us-treasury-fiscaldata
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install us-treasury-fiscaldata --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install us-treasury-fiscaldata --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install us-treasury-fiscaldata --agent claude-code
npx -y @mvanhorn/printing-press-library install us-treasury-fiscaldata --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/other/us-treasury-fiscaldata/cmd/us-treasury-fiscaldata-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/us-treasury-fiscaldata-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install us-treasury-fiscaldata --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-us-treasury-fiscaldata --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-us-treasury-fiscaldata --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install us-treasury-fiscaldata --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/us-treasury-fiscaldata-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and its companion CLI, then configure the server manually. The answer and table tools run through the companion `us-treasury-fiscaldata-pp-cli` binary, so both must be on your PATH.

```bash
go install github.com/mvanhorn/printing-press-library/library/other/us-treasury-fiscaldata/cmd/us-treasury-fiscaldata-pp-mcp@latest
go install github.com/mvanhorn/printing-press-library/library/other/us-treasury-fiscaldata/cmd/us-treasury-fiscaldata-pp-cli@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "us-treasury-fiscaldata": {
      "command": "us-treasury-fiscaldata-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`us-treasury-fiscaldata-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `US_TREASURY_FISCALDATA_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `US_TREASURY_FISCALDATA_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export US_TREASURY_FISCALDATA_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
us-treasury-fiscaldata-pp-mcp --transport http
```

Set `US_TREASURY_FISCALDATA_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Confirm the CLI is installed; no key is needed
us-treasury-fiscaldata-pp-cli doctor --dry-run

# Latest total public debt outstanding
us-treasury-fiscaldata-pp-cli debt-to-the-penny --sort=-record_date --page-size 1

# How much the debt changed since a date
us-treasury-fiscaldata-pp-cli debt change --from 2025-01-01

# Treasury reporting rate in effect on a date
us-treasury-fiscaldata-pp-cli fx rate canada --as-of 2026-11-15

# See valid field names before filtering a table
us-treasury-fiscaldata-pp-cli catalog fields avg_interest_rates

```

## Unique Features

### Answers, not rows
- **`debt change`** — Total public debt on one or two dates, with weekends and holidays snapped to the latest published record on or before each date, plus the dollar and percent change.

  _Reach for this when asked how much the national debt is on a date or how much it grew over a period._

  ```bash
  us-treasury-fiscaldata-pp-cli debt change --from 2025-01-01 --to 2025-12-31 --agent
  ```
- **`fx rate`** — The Treasury reporting exchange rate in effect for a currency on any date, optionally converting an amount to dollars.

  _Use it for federal-reporting currency conversions instead of guessing which quarterly row applies._

  ```bash
  us-treasury-fiscaldata-pp-cli fx rate canada --as-of 2026-11-15 --amount 2500 --agent
  ```
- **`debt limit`** — The statutory debt limit, the debt subject to it, and the remaining headroom from the Daily Treasury Statement.

  _Use it during debt-ceiling questions; it returns one headroom number with its inputs._

  ```bash
  us-treasury-fiscaldata-pp-cli debt limit --agent
  ```
- **`deficit ytd`** — Fiscal year-to-date receipts, outlays and deficit next to the same months of the prior fiscal year.

  _Use it for 'how big is the deficit so far this year versus last year'._

  ```bash
  us-treasury-fiscaldata-pp-cli deficit ytd --agent
  ```
- **`cash balance`** — Treasury General Account closing balance by day with the day-over-day change.

  _Use it for 'how much cash does the Treasury have' without knowing DTS row labels._

  ```bash
  us-treasury-fiscaldata-pp-cli cash balance --days 5 --agent
  ```

### Discovery
- **`catalog fields`** — Field names, labels, data types and definitions for any table, looked up by API path or command name.

  _Call it before building a --filter or --fields expression for an unfamiliar table._

  ```bash
  us-treasury-fiscaldata-pp-cli catalog fields debt_to_penny --agent
  ```

## Recipes

### Debt growth this year

```bash
us-treasury-fiscaldata-pp-cli debt change --from 2026-01-01 --agent
```

Debt on Jan 1 (snapped to the latest published record on or before it) versus the latest figure.

### Average T-bill rate trend

```bash
us-treasury-fiscaldata-pp-cli average-interest-rates-treasury-securities --filter 'security_desc:eq:Treasury Bills' --sort=-record_date --page-size 12 --agent --select record_date,avg_interest_rate_amt
```

Last 12 months of the average interest rate on Treasury bills, narrowed to two fields.

### Convert euros at the Treasury rate

```bash
us-treasury-fiscaldata-pp-cli fx rate euro --as-of 2026-06-30 --amount 1000
```

Picks the quarterly rate in effect on the date and converts the amount.

### Debt ceiling headroom

```bash
us-treasury-fiscaldata-pp-cli debt limit --agent
```

Statutory limit minus debt subject to limit from the latest Daily Treasury Statement.

## Usage

Run `us-treasury-fiscaldata-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `US_TREASURY_FISCALDATA_CONFIG_DIR`, `US_TREASURY_FISCALDATA_DATA_DIR`, `US_TREASURY_FISCALDATA_STATE_DIR`, or `US_TREASURY_FISCALDATA_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `US_TREASURY_FISCALDATA_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export US_TREASURY_FISCALDATA_HOME=/srv/us-treasury-fiscaldata
us-treasury-fiscaldata-pp-cli doctor
```

Under `US_TREASURY_FISCALDATA_HOME=/srv/us-treasury-fiscaldata`, the four dirs resolve to `/srv/us-treasury-fiscaldata/config`, `/srv/us-treasury-fiscaldata/data`, `/srv/us-treasury-fiscaldata/state`, and `/srv/us-treasury-fiscaldata/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:US_TREASURY_FISCALDATA_HOME = "C:\srv\us-treasury-fiscaldata"
us-treasury-fiscaldata-pp-cli doctor
```

Under `$env:US_TREASURY_FISCALDATA_HOME = "C:\srv\us-treasury-fiscaldata"`, the four dirs resolve to `C:\srv\us-treasury-fiscaldata\config`, `C:\srv\us-treasury-fiscaldata\data`, `C:\srv\us-treasury-fiscaldata\state`, and `C:\srv\us-treasury-fiscaldata\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "us-treasury-fiscaldata": {
      "command": "us-treasury-fiscaldata-pp-mcp",
      "env": {
        "US_TREASURY_FISCALDATA_HOME": "/srv/us-treasury-fiscaldata"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `US_TREASURY_FISCALDATA_DATA_DIR` overrides an explicit `--home` for that kind. Use `US_TREASURY_FISCALDATA_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `US_TREASURY_FISCALDATA_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `us-treasury-fiscaldata-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `us-treasury-fiscaldata-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `us-treasury-fiscaldata-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `US_TREASURY_FISCALDATA_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `US_TREASURY_FISCALDATA_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### average-interest-rates-treasury-securities

Average Interest Rates on U.S. Treasury Securities (Monthly): Learn how average monthly interest rates on a variety of marketable and non-marketable U.S. Treasury securities have changed over time.

- **`us-treasury-fiscaldata-pp-cli average-interest-rates-treasury-securities`** - Average Interest Rates on U.S. Treasury Securities: Average interest rates for marketable and non-marketable securities.

### catalog

Fiscal Data metadata catalog: every dataset, table, endpoint, update frequency, date coverage and field definitions

- **`us-treasury-fiscaldata-pp-cli catalog`** - List every Fiscal Data dataset with its tables, endpoints, date coverage and field definitions

### daily-government-account-series

Government Account Series Daily Activity Summary (Daily): The Government Account Series (GAS) Daily Activity Summary dataset contains GAS securities activity amounts for specific federal government accounts, including trust funds. The GAS...

- **`us-treasury-fiscaldata-pp-cli daily-government-account-series gas-daily-activity-totals`** - Government Account Series Daily Activity Totals: The Government Account Series Daily Activity Totals table contains the total and subtotal daily activity amounts categorized by Total Government Account Series, Total Held by the Public, and...
- **`us-treasury-fiscaldata-pp-cli daily-government-account-series gas-held-by-public-daily-activity`** - Held by the Public Daily Activity: The Held by the Public Daily Activity table contains the daily activity Government Account Series amounts categorized by specific Held by the Public account descriptions.
- **`us-treasury-fiscaldata-pp-cli daily-government-account-series gas-intragov-holdings-daily-activity`** - Intragovernmental Holdings Daily Activity: The Intragovernmental Holdings Daily Activity table contains the daily activity Government Account Series amounts categorized by specific Intragovernmental Holdings account descriptions.

### daily-treasury-statement

Daily Treasury Statement (DTS) (Daily): Get data on the daily cash and debt operations of the U.S. Treasury, including cash balance, deposits, and withdrawals; income tax refunds; and debt transactions.

- **`us-treasury-fiscaldata-pp-cli daily-treasury-statement adjustment-public-debt-transactions-cash-basis`** - Adjustment of Public Debt Transactions to Cash Basis: This table represents cash basis adjustments to the issues and redemptions of Treasury securities in the Public Debt Transactions table. All figures are rounded to the nearest million.
- **`us-treasury-fiscaldata-pp-cli daily-treasury-statement debt-subject-to-limit`** - Debt Subject to Limit: This table represents the breakdown of total public debt outstanding as it relates to the statutory debt limit. All figures are rounded to the nearest million.
- **`us-treasury-fiscaldata-pp-cli daily-treasury-statement deposits-withdrawals-operating-cash`** - Deposits and Withdrawals of Operating Cash: This table represents deposits and withdrawals from the Treasury General Account. A summary of changes to the Treasury General Account can be found in the Operating Cash Balance table. All...
- **`us-treasury-fiscaldata-pp-cli daily-treasury-statement federal-tax-deposits`** - Federal Tax Deposits: This table represents the breakdown of taxes that are received by the federal government. Federal taxes received are represented as deposits in the Deposits and Withdrawals of Operating Cash table. All figures are...
- **`us-treasury-fiscaldata-pp-cli daily-treasury-statement income-tax-refunds-issued`** - Income Tax Refunds Issued: This table represents the breakdown of tax refunds by recipient (individual vs business) and type (check vs electronic funds transfer). Tax refunds are also represented as withdrawals in the Deposits and...
- **`us-treasury-fiscaldata-pp-cli daily-treasury-statement inter-agency-tax-transfers`** - Inter-Agency Tax Transfers: This table represents the breakdown of inter-agency tax transfers within the federal government. All figures are rounded to the nearest million.
- **`us-treasury-fiscaldata-pp-cli daily-treasury-statement operating-cash-balance`** - Operating Cash Balance: This table represents the Treasury General Account balance. Additional detail on changes to the Treasury General Account can be found in the Deposits and Withdrawals of Operating Cash table. All figures are rounded...
- **`us-treasury-fiscaldata-pp-cli daily-treasury-statement public-debt-transactions`** - Public Debt Transactions: This table represents the issues and redemption of marketable and nonmarketable securities. All figures are rounded to the nearest million.
- **`us-treasury-fiscaldata-pp-cli daily-treasury-statement short-term-cash-investments`** - Short-Term Cash Investments: This table represents the amount Treasury has in short-term cash investments. Deposits and withdrawals of short-term cash investments are also represented in the Deposits and Withdrawals of Operating Cash...

### debt-to-the-penny

Debt to the Penny (Daily): Total outstanding debt of the U.S. government reported daily. Includes a breakout of intragovernmental holdings (federal debt held by U.S. government) and debt held by the public (federal debt held by entities...

- **`us-treasury-fiscaldata-pp-cli debt-to-the-penny`** - Debt to the Penny: Outstanding U.S. debt on a daily basis.

### delinquent-debt-referral-compliance

120 Day Delinquent Debt Referral Compliance Report (Quarterly): Tracking federal agency compliance with DATA Act requirements on referring delinquent debt and the number of eligible and referred debts quarterly.

- **`us-treasury-fiscaldata-pp-cli delinquent-debt-referral-compliance`** - 120 Day Delinquent Debt Referral Compliance Report: The 120 Day Delinquent Debt Referral Compliance Report provides access to tracking and benchmarking compliance with the requirements of a key provision of the Digital Accountability and...

### electronic-securities-transactions

Electronic Securities Transactions (Monthly): Data on monthly sales, incoming transfers, redemptions, amount outstanding, and number of accounts in TreasuryDirect.

- **`us-treasury-fiscaldata-pp-cli electronic-securities-transactions securities-accounts`** - Accounts: Securities Issued in TreasuryDirect: Accounts provides the count of unrestricted primary accounts and funded accounts in TreasuryDirect.
- **`us-treasury-fiscaldata-pp-cli electronic-securities-transactions securities-c-of-i`** - Certificates of Indebtedness: Securities Issued In TreasuryDirect: Certificates of Indebtedness provides the dollar amount of outstanding certificates of indebtedness issued in TreasuryDirect.
- **`us-treasury-fiscaldata-pp-cli electronic-securities-transactions securities-conversions`** - Conversions of Paper Savings Bonds: Securities Issued in TreasuryDirect: Conversions of Paper Savings Bonds provides the count and dollar value of paper savings bonds converted to electronic savings bonds in TreasuryDirect.
- **`us-treasury-fiscaldata-pp-cli electronic-securities-transactions securities-outstanding`** - Outstanding: Securities Issued in TreasuryDirect: Outstanding provides the dollar value for marketable securities and savings bonds outstanding in TreasuryDirect. Securities are available by security class: bills, notes, bonds, and TIPS...
- **`us-treasury-fiscaldata-pp-cli electronic-securities-transactions securities-redemptions`** - Redemptions: Securities Issued in TreasuryDirect: Redemptions provides the count and dollar value for marketable securities and savings bonds redeemed in TreasuryDirect. Securities are available by security class: bills, notes, bonds, and...
- **`us-treasury-fiscaldata-pp-cli electronic-securities-transactions securities-sales`** - Sales: Securities Issued in TreasuryDirect: Sales provides gross sales, returns, net sales, and count of securities for marketable securities and savings bonds issued in TreasuryDirect. Securities are available by security class: bills,...
- **`us-treasury-fiscaldata-pp-cli electronic-securities-transactions securities-sales-term`** - Sales by Term: Securities Issued in TreasuryDirect: Sales by Term provides the count and dollar value of marketable securities and savings bonds issued in TreasuryDirect by term. Securities are available by security class: bills, notes,...
- **`us-treasury-fiscaldata-pp-cli electronic-securities-transactions securities-transfers`** - Transfers of Marketable Securities: Securities Issued In TreasuryDirect: Transfers of Marketable Securities provides the count and dollar value for marketable securities transferred to TreasuryDirect from legacy Treasury Direct, legacy...

### fbp-distribution-transaction-data

Federal Borrowings Program Distribution and Transaction Data (Daily): U.S. Treasury loans and interest receivable balances associated with each individual borrowing agency's expenditure Treasury Account Symbol.

- **`us-treasury-fiscaldata-pp-cli fbp-distribution-transaction-data fbp-balances`** - Balances: This table contains Loans Receivable outstanding and the related accrued Interest Receivable for each individual loan within the specified account portfolio.
- **`us-treasury-fiscaldata-pp-cli fbp-distribution-transaction-data fbp-future-dated-transactions`** - Future-Dated Transactions: This table contains other principal and accrued interest outstanding, such as the accrued interest on early repayments for credit reform programs, overdue principal on matured loans, and overdue interest.

### fbp-interest-on-uninvested-funds

Federal Borrowings Program: Interest on Uninvested Funds (Quarterly): A quarterly report containing interest balances associated with Treasury's Credit Reform: Interest Paid on Uninvested Funds account.

- **`us-treasury-fiscaldata-pp-cli fbp-interest-on-uninvested-funds`** - Federal Borrowings Program: Interest on Uninvested Funds: A quarterly report containing interest balances associated with Treasury's Credit Reform: Interest Paid on Uninvested Funds account.

### fbp-summary-general-ledger-balances-report

Federal Borrowings Program: Summary General Ledger Balances Report (Monthly): A monthly summary report containing outstanding principal debt and related interest balances for all borrowing accounts.

- **`us-treasury-fiscaldata-pp-cli fbp-summary-general-ledger-balances-report fbp-gl-borrowing-balances`** - Summary General Ledger Borrowing Balances: The Summary General Ledger Borrowing Balances table provides Treasury Loans Receivable, Capitalized Interest Receivable, Interest Receivable, Interest Revenue, Gain, and Loss balances associated...
- **`us-treasury-fiscaldata-pp-cli fbp-summary-general-ledger-balances-report fbp-gl-repay-advance-balances`** - Summary General Ledger Repayable Advance Balances: The Summary General Ledger Repayable Advance Balances table provides Treasury Loans Receivable, Capitalized Interest Receivable, Interest Receivable, Interest Revenue, Gain, and Loss...

### fed-credit-similar-maturity-rates

Federal Credit Similar Maturity Rates (Annually): Annual rates for outstanding fixed-rate Treasury securities, categorized on the basis of their remaining maturity.

- **`us-treasury-fiscaldata-pp-cli fed-credit-similar-maturity-rates`** - Federal Credit Similar Maturity Rates: The Federal Credit Similar Maturity Rates table provides the annual rates for outstanding fixed-rate Treasury securities, categorized on the basis of their remaining maturity.

### federal-investments-program-principal-outstanding

Federal Investments Program: Principal Outstanding (Monthly): All securities held by type of security and for each Government Account Series Investment agency.

- **`us-treasury-fiscaldata-pp-cli federal-investments-program-principal-outstanding fip-principal-outstanding-table1`** - Principal Outstanding: This table provides information on shares/par amounts by security sectors for a specific account statement number.
- **`us-treasury-fiscaldata-pp-cli federal-investments-program-principal-outstanding fip-principal-outstanding-table2`** - Total Outstanding Inflation Compensation: This table provides inflation compensation (accrued) totals for specific accounts.

### federal-investments-program-statement-of-account

Federal Investments Program: Statement of Account (Monthly): Statement of Account provides monthly reports specifying the security holdings as of the end of each month and all transaction activity during that month for each individual...

- **`us-treasury-fiscaldata-pp-cli federal-investments-program-statement-of-account fip-statement-of-account-table1`** - CARS Reporting: This table provides information on investments and earnings increases and decreases for a specific account statement number.
- **`us-treasury-fiscaldata-pp-cli federal-investments-program-statement-of-account fip-statement-of-account-table2`** - Account Position Summary: This table provides beginning and ending balances for specific categories for a specific account statement number.
- **`us-treasury-fiscaldata-pp-cli federal-investments-program-statement-of-account fip-statement-of-account-table3`** - Transaction Detail: This table provides transition details for a specific account statement number.

### fip-interest-cost-by-fund

Federal Investments Program: Interest Cost by Fund (Monthly): Premiums, discounts, accrued interest, interest payments, and inflation compensation for all federal investment accounts.

- **`us-treasury-fiscaldata-pp-cli fip-interest-cost-by-fund`** - Federal Investments Program: Interest Cost by Fund: A monthly summary report containing premiums, discounts, accrued interest collected, interest payments, and inflation compensation for all accounts invested in Government Account Series...

### frn-daily-indexes

FRN Daily Indexes (Monthly): Floating Rate Notes are issued by the U.S. Treasury. For floating rate notes, the index is the highest accepted discount rate on 13-week bills determined by Treasury auctions of those securities. We auction the...

- **`us-treasury-fiscaldata-pp-cli frn-daily-indexes frn-daily-indexes`** - FRN Daily Indexes: The FRN Daily Indexes dataset provides data on Floating Rate Notes. For floating rate notes, the index is the highest accepted discount rate on 13-week bills determined by Treasury auctions of those securities. We...
- **`us-treasury-fiscaldata-pp-cli frn-daily-indexes frn-daily-indexes-v2`** - FRN Daily Indexes (Updated): The FRN Daily Indexes dataset provides data on Floating Rate Notes. For floating rate notes, the index is the highest accepted discount rate on 13-week bills determined by Treasury auctions of those securities....

### gift-contributions-reduce-debt-held-by-public

Gift Contributions to Reduce the Public Debt (Monthly): This dataset provides the monthly total of gift contributions received by the U.S. Treasury that were donated to reduce the public debt. These donations can include money, outstanding...

- **`us-treasury-fiscaldata-pp-cli gift-contributions-reduce-debt-held-by-public`** - Gift Contributions to Reduce the Public Debt: Summary of gifts donated to the United States Government to reduce debt held by the public.

### historical-debt-outstanding

Historical Debt Outstanding (Annually): Summarizes the U.S. government's total outstanding debt at the end of each fiscal year from 1789 to the current year.

- **`us-treasury-fiscaldata-pp-cli historical-debt-outstanding`** - Historical Debt Outstanding: U.S. debt outstanding at the end of each fiscal year.

### i-bonds-interest-rates

I Bonds Interest Rates (Semi-Annually): The I Bonds Rates Table contains all fixed rates, inflation rates, and composite rates for all Series I savings bonds issued.

- **`us-treasury-fiscaldata-pp-cli i-bonds-interest-rates`** - I Bonds Interest Rates Table: The I Bonds Interest Rates Table contains all fixed rates, inflation rates, and composite rates for all Series I savings bonds issued. The interest rate on a Series I savings bond changes every 6 months based...

### interest-expense-debt-outstanding

Interest Expense on the Public Debt Outstanding (Monthly): This dataset shows how much the U.S. government pays in interest on its debt. Amount values are provided for the current month and the fiscal year-to-date.

- **`us-treasury-fiscaldata-pp-cli interest-expense-debt-outstanding`** - Interest Expense on the Public Debt Outstanding: The Interest Expense on the Debt Outstanding is a monthly summary of the cost of interest on U.S. debt, including U.S. Treasury notes and bonds, foreign and domestic series certificates of...

### judgment-fund-report-to-congress

Judgment Fund: Annual Report to Congress (Annually): Listing of payments made through the Judgment Fund including the amount paid out, judgment type, legal representatives, agency, and associated costs.

- **`us-treasury-fiscaldata-pp-cli judgment-fund-report-to-congress`** - Judgment Fund: Annual Report to Congress: This table provides a listing of payments made through the Judgment Fund including the amount paid out, judgment type, legal representatives, agencies involved, and associated costs.

### monthly-statement-public-debt

U.S. Treasury Monthly Statement of the Public Debt (MSPD) (Monthly): High-level information on the federal government's outstanding debts, holdings, and the statutory debt limit. Data is reported monthly.

- **`us-treasury-fiscaldata-pp-cli monthly-statement-public-debt mspd-table-1`** - Summary of Treasury Securities Outstanding: A table that summarizes the amounts outstanding for all the securities issued by the Bureau of the Fiscal Service that makes up the Total Public Debt Outstanding amount.
- **`us-treasury-fiscaldata-pp-cli monthly-statement-public-debt mspd-table-2`** - Statutory Debt Limit: A table that summarizes the amounts outstanding for the securities issued by the Bureau of the Fiscal Service adjusted for Unamortized Discount on Treasury Bills and Zero Coupon Treasury Bonds, Other Debt (old debt...
- **`us-treasury-fiscaldata-pp-cli monthly-statement-public-debt mspd-table-3`** - Detail of Treasury Securities Outstanding: A table that shows details on marketable and non-marketable Treasury securities that are outstanding as of the last business day of the month.
- **`us-treasury-fiscaldata-pp-cli monthly-statement-public-debt mspd-table-3-market`** - Detail of Marketable Treasury Securities Outstanding: A table that shows in detail by CUSIP, interest rate, the issue date, maturity date, interest payment dates and amounts outstanding for unmatured Bills, Notes, Bonds, Treasury...
- **`us-treasury-fiscaldata-pp-cli monthly-statement-public-debt mspd-table-3-nonmarket`** - Detail of Non-Marketable Treasury Securities Outstanding: A table that summarizes the monthly activity and current month amounts outstanding for Savings Bonds, Government Account Series, and State and Local Government Series securities...
- **`us-treasury-fiscaldata-pp-cli monthly-statement-public-debt mspd-table-4`** - Historical Data: A table that shows the historical breakdown of the Debt Held by the Public, Intragovernmental Holdings and the Total Public Debt Outstanding.
- **`us-treasury-fiscaldata-pp-cli monthly-statement-public-debt mspd-table-5`** - Holdings of Treasury Securities in Stripped Form: A table that shows in detail by CUSIP, the interest rate, the STRIP CUSIP, maturity date, and amounts outstanding for securities held in unstripped form, stripped form and amount that have...

### monthly-treasury-statement

Monthly Treasury Statement (MTS) (Monthly): The Monthly Treasury Statement (MTS) dataset provides information on receipts and outlays of the Federal Government.

- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-distributed-offsetting-receipts`** - Monthly Distributed Offsetting Receipts: This report contains transactions that have been identified by the Office of Management and Budget as distributed offsetting receipts. The report is based on the receipt type as assigned in OMB...
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-receipts-outlays-deficit-surplus`** - Monthly Receipts Outlays and Deficit/Surplus Amounts: This series of monthly amounts contains total receipts, total outlays, the budget deficit/surplus by month and various sources used to finance the deficit or dispose of a surplus...
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-1`** - Summary of Receipts, Outlays, and the Deficit/Surplus of the U.S. Government: This summary table shows the total amount of receipts and outlays and the amount of the budget surplus/deficit by month for the current and prior fiscal years....
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-2`** - Summary of Budget and Off-Budget Results and Financing of the U.S. Government: This summary table shows the on-budget and off-budget receipts and outlays, the on-budget and off-budget surplus/deficit, and the means of financing the budget...
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-3`** - Summary of Receipts and Outlays of the U.S. Government: This summary table shows, for Budget Receipts, the total amount of activity for the current month, the current fiscal year-to-date, the comparable prior period year-to-date and the...
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-4`** - Receipts of the U.S. Government: This table shows the gross receipts, refunds and net receipts for the current month, the current fiscal year-to-date and the prior fiscal year-to-date for the various receipts of the federal government....
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-5`** - Outlays of the U.S. Government: This table shows the gross outlays, applicable receipts and net outlays for the current month, current fiscal year-to-date and prior fiscal year-to-date by various agency programs accounted for in the budget...
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-5m`** - Receipts Offset Against Outlays: This table details the receipts offset against outlays for the current fiscal year to date and over the comparable period for the prior fiscal year by its classification.
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-6`** - Means of Financing the Deficit or Disposition of Surplus by the U.S. Government: This table shows the net transactions for the current month, and the current and prior fiscal year-to-date, as well as account balances for the beginning of...
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-6a`** - Analysis of Change in Excess of Liabilities of the U.S. Government: This table is a subsidiary table for Means of Financing the Deficit or Disposition of Surplus by the U.S. Government providing a detailed view of the Change in Excess of...
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-6b`** - Securities Issued by Federal Agencies Under Special Financing Authorities: This table is a subsidiary table for Means of Financing the Deficit or Disposition of Surplus by the U.S. Government providing a detailed view of the transactions...
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-6c`** - Federal Agency Borrowing Financed Through the Issue of Treasury Securities: This table is a subsidiary table for Means of Financing the Deficit or Disposition of Surplus by the U.S. Government, providing a detailed view of transactions and...
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-6d`** - Investments of Federal Government Accounts in Federal Securities: This table is a subsidiary table for Means of Financing the Deficit or Disposition of Surplus by the U.S. Government providing a detailed view of federal funds and trust...
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-6e`** - Guaranteed and Direct Loan Financing, Net Activity: This table is a subsidiary table for Means of Financing the Deficit or Disposition of Surplus by the U.S. Government providing a detailed view of all direct and guaranteed loan financing...
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-7`** - Receipts and Outlays of the U.S. Government by Month: This table shows the receipts and outlays of the United States Government by month for the current fiscal year, up to and including the current accounting month. The table also shows...
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-8`** - Trust Fund Impact on Budget Results and Investment Holdings: This table shows the total receipts and outlays and the resulting surplus or deficit (shown on the table as excess) for the current month and the current fiscal year-to-date for...
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-9`** - Summary of Receipts by Source, and Outlays by Function of the U.S. Government: This summary table shows, for Budget Receipts, the total amount of activity for the current month, the current fiscal year-to-date, the comparable prior period...
- **`us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-9-outlays-functions-subfunctions`** - Summary of Outlays by Function and Subfunction of the U.S. Government: This summary table shows, for Budget Outlays, the total amount of activity for the current month, the current fiscal year-to-date, the comparable prior period...

### qtcb-historical-interest-rates

Historical Qualified Tax Credit Bond Interest Rates (Daily (Discontinued)): Archive of historical interest rates for Qualified Tax Credit Bonds (QTCB) through January 29, 2018. QTCBs are no longer being issued.

- **`us-treasury-fiscaldata-pp-cli qtcb-historical-interest-rates`** - Historical Qualified Tax Credit Bond Interest Rates: Historical interest rate, term to maturity, and permitted sinking fund yield for qualified tax credit bonds reported daily through January 30, 2018.

### receipts-by-department

Receipts by Department (Annually): The Receipts by Department dataset contains receipt amounts categorized by agency identifier and account symbols.

- **`us-treasury-fiscaldata-pp-cli receipts-by-department`** - Receipts by Department: The Receipts by Department table contains receipt line item amounts categorized by agency identifier, MAIN and SUB codes, and A code, if applicable

### record-setting-auction-data

Record-Setting Treasury Securities Auction Data (As Needed): Record highs and lows from Treasury securities auctions, including rates and yields, offers, security type and term, and the date of the record-setting auction.

- **`us-treasury-fiscaldata-pp-cli record-setting-auction-data`** - Record-Setting Auction: Rates, yields, offering, and auction dates of record high and low Treasury Bills, Notes, Bonds, Treasury Inflation-Protected Securities, Floating Rate Notes and Cash Management Bills.

### redemption-tables

Accrual Savings Bonds Redemption Tables (Discontinued) (Semi-Annually (Discontinued)): This dataset contains monthly tables that list the redemption value, interest earned, and yield of accrual savings bonds issued as far back as 1941....

- **`us-treasury-fiscaldata-pp-cli redemption-tables`** - Redemption Tables: The Redemption Tables dataset contains monthly tables that list the redemption value, interest earned, and yield of accrual savings bonds purchased since 1941. Each monthly report lists the redemption value of all bonds...

### revenue-collections-management

U.S. Government Revenue Collections (Daily): Daily overview of federal revenue collections such as income tax deposits, customs duties, fees for government service, fines, and loan repayments.

- **`us-treasury-fiscaldata-pp-cli revenue-collections-management`** - U.S. Government Revenue Collections: A daily overview of federal revenue collections such as individual and corporate income tax deposits, customs duties, fees for government service, fines, and loan repayments. These collections can be...

### savings-bond-value-files

Savings Bonds Value Files (Semi-Annually): Developer-friendly plaintext version of Accrual Savings Bonds Redemption Tables information that uses encoded strings to denote redemption value at different times. This dataset is meant for...

- **`us-treasury-fiscaldata-pp-cli savings-bond-value-files`** - Savings Bonds Value Files: The Savings Bond Value Files dataset is used by developers of bond pricing programs to update their systems with new redemption values for accrual savings bonds (Series E, EE, I & Savings Notes). The core data is...

### savings-bonds-issues-redemptions-maturities-by-series

U.S. Treasury Savings Bonds: Issues, Redemptions, and Maturities by Series (Monthly): Number of Treasury savings bonds that are issued, redeemed, or outstanding in a given month, broken down by savings bond series type and maturity.

- **`us-treasury-fiscaldata-pp-cli savings-bonds-issues-redemptions-maturities-by-series savings-bonds-mud`** - Matured Unredeemed Debt: Savings bonds that have met their maturity date and have not been requested by the customer to be redeemed.
- **`us-treasury-fiscaldata-pp-cli savings-bonds-issues-redemptions-maturities-by-series savings-bonds-pcs`** - Piece Information by Series: Total number of savings bonds by series issued, redeemed and outstanding as of the record_date.
- **`us-treasury-fiscaldata-pp-cli savings-bonds-issues-redemptions-maturities-by-series savings-bonds-report`** - Paper Savings Bonds Issues, Redemptions, and Maturities by Series: For each series of Treasury savings bonds, this dataset details how many are issued and redeemed, the difference of these two values is how many are outstanding, which is...

### savings-bonds-securities

Savings Bonds Securities Sold (Discontinued) (Monthly (Discontinued)): Number of non-marketable savings bonds that have been sold and their value, reported each month. This dataset also contains information about the interest rates and...

- **`us-treasury-fiscaldata-pp-cli savings-bonds-securities`** - Savings Bonds Securities: Statistics on sold, redeemed, outstanding, and interest rates of non-marketable savings bonds.

### schedules-federal-debt

Schedules of Federal Debt (Monthly): Monthly and fiscal year-to-date increases and decreases in federal debt. The data is broken out by debt holder type, principal, interest, and premiums/discounts.

- **`us-treasury-fiscaldata-pp-cli schedules-federal-debt schedules-fed-debt`** - Schedules of Federal Debt by Month: This table represents monthly activity for the Federal Debt Managed by the Bureau of the Fiscal Service separated by Held by the Public and Intragovernmental Debt Holdings totaled by Principal, Accrued...
- **`us-treasury-fiscaldata-pp-cli schedules-federal-debt schedules-fed-debt-fytd`** - Schedules of Federal Debt, Fiscal Year-to-Date: This table represents fiscal year-to-date activity for the Federal Debt Managed by the Bureau of the Fiscal Service separated by Held by the Public and Intragovernmental Debt Holdings totaled...

### schedules-federal-debt-daily

Schedules of Federal Debt by Day (Daily): Daily activity of federal debt. The data is broken out by Held by the Public and Intragovernmental Debt Holdings amounts.

- **`us-treasury-fiscaldata-pp-cli schedules-federal-debt-daily schedules-fed-debt-daily-activity`** - Daily Activity : The Daily Activity Table provides daily changes in federal debt. The data notes whether the debt is debt held by the public or intragovernmental holdings. These two categories are further broken down into borrowing,...
- **`us-treasury-fiscaldata-pp-cli schedules-federal-debt-daily schedules-fed-debt-daily-summary`** - Daily Summary: The Daily Activity Table provides daily federal debt balances. The data is broken out by debt held by the public and intragovernmental holdings amounts. These amounts include principal, accrued interest payable, and net...

### slgs-daily-rate-table

State and Local Government Series (SLGS) Daily Rate Table (Daily): Interest rates for time deposit securities with a maturity of one month up to 40 years and a daily rate for demand deposits.

- **`us-treasury-fiscaldata-pp-cli slgs-daily-rate-table slgs-demand-deposit-rates`** - Demand Deposit Rate: The Demand Deposit Rate table provides daily rates for demand deposit securities. The Demand Deposit rate covers all Demand Deposit securities issued, regardless of the redemption date.
- **`us-treasury-fiscaldata-pp-cli slgs-daily-rate-table slgs-time-deposit-rates`** - Time Deposit Rate: The Time Deposit Rate table provides daily rates for time deposit securities based on security life.

### slgs-securities

State and Local Government Series Securities (Non-Marketable) (Daily): Information about non-marketable State and Local Government Securities that have been sold, their value, and their timeline to maturity.

- **`us-treasury-fiscaldata-pp-cli slgs-securities`** - State and Local Government Series Securities (Non-Marketable): Recap of State and Local Government Series (SLGS) transaction and balance activity updated daily including subscriptions, cancellations, issues, outstanding, and redemptions of...

### slgs-securities-program-stats

Monthly State and Local Government Series (SLGS) Securities Program (Monthly): Monthly balances for securities outstanding and principal outstanding for State and Local Government Series (SLGS) securities.

- **`us-treasury-fiscaldata-pp-cli slgs-securities-program-stats`** - Monthly State and Local Government Series (SLGS) Securities Program: Monthly balances for securities outstanding and principal outstanding for State and Local Government Series (SLGS) securities.

### ssa-title-xii-advance-activities

Advances to State Unemployment Funds (Social Security Act Title XII) (Daily): Data on how much the states are borrowing from the Federal Unemployment Trust Fund in order to pay unemployment benefits.

- **`us-treasury-fiscaldata-pp-cli ssa-title-xii-advance-activities`** - Advances to State Unemployment Funds (Social Security Act Title XII): This table shows what states and territories are borrowing from the federal Unemployment Trust Fund in order to pay out unemployment benefits.

### status-report-government-gold-reserve

U.S. Treasury-Owned Gold (Monthly): Information on the amount of gold that is available across various U.S. Treasury-maintained locations, as well as data on the weight and book value of these gold reserves.

- **`us-treasury-fiscaldata-pp-cli status-report-government-gold-reserve`** - U.S. Treasury-Owned Gold: The amount of gold the U.S. Treasury holds in both weight and value.

### tips-cpi-data

TIPS and CPI Data (Monthly): Treasury Inflation Protected Securities (TIPS) issued by the U.S. Treasury and Consumer Price Index (CPI) numbers released by the Bureau of Labor Statistics (BLS).

- **`us-treasury-fiscaldata-pp-cli tips-cpi-data tips-cpi-data-detail`** - Reference CPI Numbers and Daily Index Ratios Details Table: The Reference CPI Numbers and Daily Index Ratios Details Table contains the reference CPI and index ratio for each index date corresponding to each CUSIP.
- **`us-treasury-fiscaldata-pp-cli tips-cpi-data tips-cpi-data-detail-v2`** - Reference CPI Numbers and Daily Index Ratios Details Table (Updated): The Reference CPI Numbers and Daily Index Ratios Details Table contains the reference CPI and index ratio for each index date corresponding to each CUSIP.
- **`us-treasury-fiscaldata-pp-cli tips-cpi-data tips-cpi-data-summary`** - Reference CPI Numbers and Daily Index Ratios Summary Table: The Reference CPI Numbers and Daily Index Ratios Summary Table contains overarching security information such as interest rate, security term, original auction date, and reference...
- **`us-treasury-fiscaldata-pp-cli tips-cpi-data tips-cpi-data-summary-v2`** - Reference CPI Numbers and Daily Index Ratios Summary Table (Updated): The Reference CPI Numbers and Daily Index Ratios Summary Table contains overarching security information such as interest rate, security term, original auction date, and...

### top-treasury-offset-program

Treasury Offset Program (TOP) (Monthly): This dataset shows how Treasury offsets federal payments, such as tax refunds, to pay off delinquent debts such as unpaid child support.

- **`us-treasury-fiscaldata-pp-cli top-treasury-offset-program`** - Treasury Offset Program: Provides delinquent debt collections by Treasury Offset Program via Federal and state programs.

### treasury-bulletin

Treasury Bulletin (Quarterly): Machine readable data of select Treasury Bulletin tables. These tables include those located within the Fiscal Service Operations (FFO-5 and FFO-6), ownership of federal securities, U.S. currency and coin...

- **`us-treasury-fiscaldata-pp-cli treasury-bulletin esf1-balances`** - ESF-1 - Balances: The Exchange Stabilization Fund Balances (ESF-1) table presents the assets, liabilities, and net position of the fund. The figures are in U.S. dollars. Amounts and transactions pertaining to foreign currencies and special...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin esf2-statement-net-cost`** - ESF-2 - Statement of Net Cost: The Exchange Stabilization Fund Statement of Net Cost (ESF-2) table shows net cost from operations for the current quarter and year-to-date. Figures are in U.S. dollars computed according to the accrual...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin fcp1-weekly-report-major-market-participants`** - FCP-1 - Weekly Report of Major Market Participants: The Foreign Currency Positions Weekly Report of Major Market Participants contains foreign currency holdings of large foreign exchange market participants. This table presents the...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin fcp2-monthly-report-major-market-participants`** - FCP-2 - Monthly Report of Major Market Participants: The Foreign Currency Positions Monthly Report of Major Market Participants contains foreign currency holdings of large foreign exchange market participants. This table presents more...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin fcp3-quarterly-report-large-market-participants`** - FCP-3 - Quarterly Report of Large Market Participants: The Foreign Currency Positions Quarterly Report of Large Market Participants contains foreign currency holdings of large foreign exchange market participants. This table presents...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin ffo5-internal-revenue-by-state`** - FFO-5 - Internal Revenue Receipts by State: The Internal Revenue Receipts by State table summarizes internal revenue receipts by states and by type of tax. Amounts reported are collections made in a fiscal year. They span several tax...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin ffo6-customs-border-protection-collections`** - FFO-6 - Customs and Border Protection Collection of Duties, Taxes, and Fees by Districts and Ports: The Customs and Border Protection Collection of Duties, Taxes, and Fees by Districts and Ports table includes customs collection of duties,...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin ofs1-distribution-federal-securities-class-investors-type-issues`** - OFS-1 - Distribution of Federal Securities by Class of Investors and Type of Issues: The Distribution of Federal Securities by Class of Investors and Type of Issues table presents Treasury marketable andnonmarketable securities and debt...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin ofs2-estimated-ownership-treasury-securities`** - OFS-2 - Estimated Ownership of U.S. Treasury Securities: The Estimated Ownership of U.S. Treasury Securities table presents the estimated ownership of U.S. Treasury securities. Information is primarily obtained from the Federal Reserve...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin pdo1-offerings-regular-weekly-treasury-bills`** - PDO-1 - Offerings of Regular Weekly Treasury Bills: The Offerings of Regular Weekly Treasury Bills table presents the results of weekly auctions of 4, 8, 13, 17, and 26 week bills. Treasury bills mature each Thursday. Issues of 4 and 13...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin pdo2-offerings-marketable-securities-other-regular-weekly-treasury-bills`** - PDO-2 - Offerings of Marketable Securities Other than Regular Weekly Treasury Bills: The Offerings of Marketable Securities Other than Regular Weekly Treasury Bills table lists the results of auctions of marketable securities, other than...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin uscc1-amounts-outstanding-circulation`** - USCC-1 - Amounts Outstanding and in Circulation: The USCC-1 - Amounts Outstanding and in Circulation table informs the public of the total face value of currency and coin used as a medium of exchange that is in circulation. It defines the...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin uscc2-amounts-outstanding-circulation`** - USCC-2 - Amounts Outstanding and in Circulation: The USCC-2 - Amounts Outstanding and in Circulation table provides a description of the various issues of paper money by denomination. Partial notes represents value of certain partial...

### treasury-bulletin-trust-funds

Treasury Bulletin: Trust Fund Reports (Annually): Machine readable data of the Treasury Bulletin Trust Fund Reports.

- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds agriculture-disaster-relief-trust-fund-expected`** - Agriculture Disaster Relief Trust Fund Expected Condition and Results of Operations: The Agriculture Disaster Relief Trust Fund Expected Condition and Results of Operations table contains budgetary resource and outlay amounts along with a...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds agriculture-disaster-relief-trust-fund-results`** - Agriculture Disaster Relief Trust Fund Results of Operations: The Agriculture Disaster Relief Trust Fund Results of Operations table contains budgetary resource and outlay amounts along with a beginning and end of fiscal year balance, as...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds airport-airway-trust-fund-expected`** - Airport and Airway Trust Fund Expected Condition and Results of Operations: The Airport and Airway Trust Fund Expected Condition and Results of Operations table contains receipt and expense amounts along with a beginning and end of fiscal...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds airport-airway-trust-fund-results`** - Airport and Airway Trust Fund Results of Operations: The Airport and Airway Trust Fund Results of Operations table contains receipt, refund, and expense amounts along with a beginning and end of fiscal year balance, as reported in the...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds black-lung-disability-trust-fund-expected`** - Black Lung Disability Trust Fund Expected Condition and Results of Operations: The Black Lung Disability Trust Fund Expected Condition and Results of Operations table contains receipt, outlay, and expense amounts along with a beginning and...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds black-lung-disability-trust-fund-results`** - Black Lung Disability Trust Fund Results of Operations: The Black Lung Disability Trust Fund Results of Operations table contains receipt, outlay, and expense amounts along with a beginning and end of fiscal year balance, as reported in...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds harbor-maintenance-trust-fund-expected`** - Harbor Maintenance Trust Fund Expected Condition and Results of Operations: The Harbor Maintenance Trust Fund Expected Condition and Results of Operations table contains receipt and outlay amounts along with a beginning and end of fiscal...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds harbor-maintenance-trust-fund-results`** - Harbor Maintenance Trust Fund Results of Operation: The Harbor Maintenance Trust Fund Results of Operation table contains receipt and expense amounts along with a beginning and end of fiscal year balance, as reported in the Treasury...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds hazardous-substance-superfund-expected`** - Hazardous Substance Superfund Expected Condition and Results of Operations: The Hazardous Substance Superfund Expected Condition and Results of Operations table contains receipts, appropriations, and expense amounts along with a beginning...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds hazardous-substance-superfund-results`** - Hazardous Substance Superfund Results of Operations: The Hazardous Substance Superfund Results of Operations table contains receipts and expense amounts along with a beginning and end of fiscal year balance, as reported in the Treasury...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds highway-trust-fund`** - Highway Trust Fund: The Highway Trust Fund table contains commitment, cash balance, unfunded authorizations, and 48 month revenue estimate amounts, as reported in the Treasury Bulletin. The Highway Trust Fund was established on the books...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds highway-trust-fund-expected`** - Highway Trust Fund Expected Condition and Results of Operations: The Highway Trust Fund Expected Condition and Results of Operations table contains receipt and expense amounts along with a beginning and end of fiscal year balance for the...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds highway-trust-fund-results`** - Highway Trust Fund Results of Operations: The Highway Trust Fund Results of Operations table contains receipt and expense amounts along with a beginning and end of fiscal year balance, as reported in the Treasury Bulletin. The Highway...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds inland-waterways-trust-fund-expected`** - Inland Waterways Trust Fund Expected Condition and Results of Operations: The Inland Waterways Trust Fund Expected Condition and Results of Operations table contains receipt and transfer amounts along with a beginning and end of fiscal...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds inland-waterways-trust-fund-results`** - Inland Waterways Trust Fund Results of Operations: The Inland Waterways Trust Fund Results of Operations table contains receipt and transfer amounts along with a beginning and end of fiscal year balance, as reported in the Treasury...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds leaking-underground-storage-tank-trust-fund-expected`** - Leaking Underground Storage Tank Trust Fund Expected Condition and Results of Operations: The Leaking Underground Storage Tank Trust Fund Expected Condition and Results of Operations table contains receipt and appropriation amounts along...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds leaking-underground-storage-tank-trust-fund-results`** - Leaking Underground Storage Tank Trust Fund Results of Operations: The Leaking Underground Storage Tank Trust Fund Results of Operations table contains receipt, undisbursed balance, and expense amounts along with a beginning and end of...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds nuclear-waste-fund-results`** - Nuclear Waste Fund Results of Operations: The Nuclear Waste Fund Results of Operations table contains receipt, transfer, and outlay amounts along with a beginning and end of fiscal year balance, as reported in the Treasury Bulletin. The...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds oil-spill-liability-trust-fund-expected`** - Oil Spill Liability Trust Fund Expected Condition and Results of Operations: The Oil Spill Liability Trust Fund Expected Condition and Results of Operations table contains receipt and expense amounts along with a beginning and end of...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds oil-spill-liability-trust-fund-results`** - Oil Spill Liability Trust Fund Results of Operations: The Oil Spill Liability Trust Fund Results of Operations table contains revenue, expenditure, and trasnfer amounts along with a beginning and end of fiscal year balance, as reported in...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds patient-centered-outcomes-research-trust-fund-expected`** - Patient Centered Outcomes Research Trust Fund Expected Condition and Results of Operations: The Patient Centered Outcomes Research Trust Fund Expected Condition and Results of Operations table contains receipt and expenditure amounts along...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds patient-centered-outcomes-research-trust-fund-results`** - Patient Centered Outcomes Research Trust Fund Results of Operations: The Patient Centered Outcomes Research Trust Fund Results of Operations table contains receipt and expenditure amounts along with a beginning and end of fiscal year...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds reforestation-trust-fund-expected`** - Reforestation Trust Fund Expected Condition and Results of Operations: The Reforestation Trust Fund Expected Condition and Results of Operations table contains receipt and expense amounts along with a beginning and end of fiscal year...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds reforestation-trust-fund-results`** - Reforestation Trust Fund Results of Operations: The Reforestation Trust Fund Results of Operations table contains receipt, expense, and adjustment amounts along with a beginning and end of fiscal year balance, as reported in the Treasury...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds sport-fish-restoration-boating-trust-fund-expected`** - Sport Fish Restoration and Boating Trust Fund Sport Fish Expected Cond. and Results of Operations: The Sport Fish Restoration and Boating Trust Fund Sport Fish Expected Condition and Results of Operations table contains receipt and expense...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds sport-fish-restoration-boating-trust-fund-results`** - Sport Fish Restoration and Boating Trust Fund Sport Fish Restoration Results of Operations: The Sport Fish Restoration and Boating Trust Fund Sport Fish Restoration Results of Operations table contains revenue and appropriation amounts...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds uranium-enrichment-decontamination-decommissioning-fund-expected`** - Uranium Enrichment Decontamination and Decommissioning Fund Expected Cond. and Results of Operations: The Uranium Enrichment Decontamination and Decommissioning Fund Expected Condition and Results of Operations table contains recipt and...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds uranium-enrichment-decontamination-decommissioning-fund-results`** - Uranium Enrichment Decontamination and Decommissioning Fund Results of Operations: The Uranium Enrichment Decontamination and Decommissioning Fund Results of Operations table contains recipt, transfer, and outlay amounts along with a...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds us-victims-state-sponsored-terrorism-fund-expected`** - United States Victims of State Sponsored Terrorism Fund Expected Condition and Results of Operations: The United States Victims of State Sponsored Terrorism Fund Expected Condition and Results of Operations table contains receipt and...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds us-victims-state-sponsored-terrorism-fund-results`** - United States Victims of State Sponsored Terrorism Fund Results of Operations: The United States Victims of State Sponsored Terrorism Fund Results of Operations table contains receipt and outlay amounts along with a beginning and end of...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds vaccine-injury-compensation-trust-fund-expected`** - Vaccine Injury Compensation Trust Fund Expected Condition and Results of Operations: The Vaccine Injury Compensation Trust Fund Expected Condition and Results of Operations table contains receipt, outlay, and transfer amounts along with a...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds vaccine-injury-compensation-trust-fund-results`** - Vaccine Injury Compensation Trust Fund Results of Operations: The Vaccine Injury Compensation Trust Fund Results of Operations table contains receipt, expenditure, and transfer amounts along with a beginning and end of fiscal year balance,...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds wool-research-development-promotion-trust-fund-expected`** - Wool Research, Development, and Promotion Trust Fund Expected Condition and Results of Operations: The Wool Research, Development, and Promotion Trust Fund Expected Condition and Results of Operations table contains receipt and expense...
- **`us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds wool-research-development-promotion-trust-fund-results`** - Wool Research, Development, and Promotion Trust Fund Results of Operations: The Wool Research, Development, and Promotion Trust Fund Results of Operations table contains receipt and expense amounts along with a beginning and end of fiscal...

### treasury-certified-interest-rates-annual

Treasury Certified Interest Rates: Annual Certification (Annually): Interest rates certified by the U.S. Department of the Treasury for various statutory purposes.

- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-1`** - Range of Maturities: The Rang of Maturities table shows average market yields on Treasury securities, for the month of September for the fiscal year listed, at various intervals.
- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-2`** - Small Reclamation Project Act: Public Law 89-553, Section 5(c), approved September 2, 1966; to amend the Small Reclamation Project Act: a. The previous single rate methodology for grandfathered projects (Public Law 84-984, Section...
- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-3`** - U.S. Army Corps of Engineers: The U.S. Army Corps of Engineers table provides interest rates that were formally published by the Water Resources Council as well as average market yields on Treasury securities.
- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-4`** - Bureau of Reclamation: The Bureau of Reclamation table provides applicable rates for each fiscal year for computing interest on funds advanced for various Bureau of Reclamation activities.
- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-5`** - Mid-Dakota Rural Water System Act: Public Law 102-575, Title XIX - Mid-Dakota Rural Water System Act of 1992, Section 1903(e)(2), dated October 30, 1992; for computing interest on funds advanced for various Bureau of Reclamation activities.
- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-6`** - Merchant Marine Act: The Merchant Marine Act table provides applicable interest rates on nonqualified withdrawals from a Capital Construction Fund in accordance with the Merchant Marine Act of 1936 - Section 607(h)(4)(B), as amended (46...
- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-7`** - Other Specific Legislation - Calendar Year: The Other Specific Legislation - Calendar Year table provides applicable interest rates in accordance with listed legislation for each calendar year. This table corresponds to Table 8a on...
- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-8`** - Other Specific Legislation - Fiscal Year: The Other Specific Legislation - Fiscal Year table provides applicable interest rates in accordance with listed legislation for each fiscal year. This table corresponds to Table 8b on...
- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-9`** - Power Marketing Administration: The Power Marketing Administration table provides applicable interest rates in accordance with the legislation section for each fiscal year.

### treasury-certified-interest-rates-monthly

Treasury Certified Interest Rates: Monthly Certification (Monthly): Interest rates certified by the U.S. Department of the Treasury for various statutory purposes, including treasury loans.

- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-monthly tcir-monthly-table-1`** - Month Year Specific Maturities: The Treasury Loans to Government Agencies table represents the specific maturities for the Treasury Loans to Government Agencies rate changes from the previous month to the current month for a set maturity...
- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-monthly tcir-monthly-table-2`** - Month Year Range of Maturities: The Range of Maturities table provides the Treasury Loans to Government Agencies rates for the month at various intervals.
- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-monthly tcir-monthly-table-3`** - Month Year Other Treasury Borrowing Authorities: The Other Treasury Borrowing Authorities table represents the certified interest rates and legislation for Other Treasury Borrowing Authorities.
- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-monthly tcir-monthly-table-4`** - Month Year Guam Development Fund Act: The Guam Development Fund Act table provides the cerified interest rates for the Guam Development Fund Act for the month at various intervals.
- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-monthly tcir-monthly-table-5`** - Month Year Department of Defense Arms Export Control Act: For the Department of Defense Arms Export Control Act table, the rates are determined under provisions of 22 U.S.C. § 2771(c) and applied for the placement of Foreign Military Sales...
- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-monthly tcir-monthly-table-6`** - Month Year Other Specific Legislation: The Other Specific Legislation table provides applicable interest rates in accordance with listed legislation for the month.

### treasury-certified-interest-rates-quarterly

Treasury Certified Interest Rates: Quarterly Certification (Quarterly): Interest rates certified by the U.S. Department of the Treasury for various statutory purposes.

- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-quarterly tcir-quarterly-table-1`** - Interest Rates for the Reclamation Reform Act of 1982: The Reclamation Reform Act (RRA) of 1982 table represents the dollar amount sold and the average yield to maturity for a given month and year. The RRA was signed into law on October...
- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-quarterly tcir-quarterly-table-2a`** - Interest Rates for Specific Legislation 1: The Interest Rates for Specific Legislation table provides applicable interest rates in accordance with listed legislation for each quarter.
- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-quarterly tcir-quarterly-table-2b`** - Interest Rates for Specific Legislation 2: The Interest Rates for Specific Legislation table provides applicable interest rates effective in accordance with each listed legislation for each quarter.
- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-quarterly tcir-quarterly-table-3`** - Interest Rates for National Consumer Cooperative Bank: The Interest Rates for National Consumer Cooperative Bank table provides applicable, adjusted, and contract interest rates specific to the National Consumer Cooperative Bank for a...

### treasury-certified-interest-rates-semiannual

Treasury Certified Interest Rates: Semi-Annual Certification (Semi-Annually): Interest rates certified by the U.S. Department of the Treasury for various statutory purposes.

- **`us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-semiannual`** - Semi-Annual Interest Rate Certification: The following table contains rates certified by Treasury for various statutory purposes.

### treasury-managed-accounts

Treasury Managed Accounts (Quarterly): Balances of Contract Disputes Receivables, No FEAR Act Receivables, and Unclaimed Money for Treasury Managed Accounts.

- **`us-treasury-fiscaldata-pp-cli treasury-managed-accounts tma-contract-disputes`** - Contract Disputes Receivables: The Contract Disputes Receivables table provides the 020 3101000 (recoveries from Federal Agencies for Settlement of Claims from Contract Disputes) account balances within each account as identified by...
- **`us-treasury-fiscaldata-pp-cli treasury-managed-accounts tma-no-fear`** - No FEAR Act Receivables: The No FEAR Act Receivables table provides the 020 3112000 (reimbursements from federal agencies for payments made as the result of discriminatory conduct) account balances within each account as identified by...
- **`us-treasury-fiscaldata-pp-cli treasury-managed-accounts tma-unclaimed-money`** - Unclaimed Money: The Unclaimed Money table provides the 20X6133 (unclaimed moneys) account balance as identified by agency.

### treasury-report-on-receivables

Treasury Report on Receivables (TROR) (Quarterly): The Treasury Report on Receivables and Debt Collection Activities (TROR) is the federal government's primary means for collecting data on the status of non-tax receivables (delinquent and...

- **`us-treasury-fiscaldata-pp-cli treasury-report-on-receivables`** - Treasury Report on Receivables Full Data: The Treasury Report on Receivables and Debt Collection Activities (TROR) is the federal government's primary means for collecting data on the status of non-tax receivables (delinquent and...

### treasury-reporting-rates-exchange

Treasury Reporting Rates of Exchange (Quarterly): Exchange rate information for foreign currencies and their U.S. dollar equivalents, updated quarterly.

- **`us-treasury-fiscaldata-pp-cli treasury-reporting-rates-exchange rates-of-exchange`** - Treasury Reporting Rates of Exchange: Exchange rate of foreign currencies to the U.S. dollar for reporting.
- **`us-treasury-fiscaldata-pp-cli treasury-reporting-rates-exchange rates-of-exchange-source`** - Treasury Reporting Rates of Exchange Source: Exchange rate of foreign currencies to the U.S. dollar for reporting.

### treasury-securities-auctions-data

Treasury Securities Auctions Data (As Needed): U.S. Marketable Treasury securities that are sold to the public through the Treasury auction process.

- **`us-treasury-fiscaldata-pp-cli treasury-securities-auctions-data auctions-query`** - Treasury Securities Auctions Data: The Treasury Securities Auctions Data dataset provides data on announced and auctioned marketable Treasury securities. The issue date, security type, security term, maturity date, along with other...
- **`us-treasury-fiscaldata-pp-cli treasury-securities-auctions-data treasury-securities-auctions-v2`** - Treasury Securities Auctions Data (Updated): The Treasury Securities Auctions Data dataset provides data on announced and auctioned marketable Treasury securities. The issue date, security type, security term, maturity date, along with...

### treasury-securities-buybacks

Treasury Securities Buybacks (As Needed): The Treasury Securities Buybacks dataset contains data related to the U.S. Treasury buyback operations.

- **`us-treasury-fiscaldata-pp-cli treasury-securities-buybacks buybacks-operations`** - Buybacks Operations: The Buyback Operations table contains the data related to each Treasury securities buyback operation conducted. This includes buyback announcements and results.
- **`us-treasury-fiscaldata-pp-cli treasury-securities-buybacks buybacks-security-details`** - Security Details: The Security Details table contains the details of Treasury securities for each buyback operation.

### u-s-government-financial-report

Financial Report of the U.S. Government (Annually): Machine-readable data for the U.S. government’s annual financial statements that provide a comprehensive view of federal government finances.

- **`us-treasury-fiscaldata-pp-cli u-s-government-financial-report balance-sheets`** - Balance Sheets: The Balance Sheet provides an overview of the government's assets, liabilities, and net position to present a more comprehensive report of the government's financial position. The most significant assets that are reported...
- **`us-treasury-fiscaldata-pp-cli u-s-government-financial-report cash-balance`** - Statements of Changes in Cash Balance from Budget and Other Activities: The Statement of Changes in Cash Balance from Budget and Other Activities covers cash flow from budget activities, adjustments from non-cash outlays included in the...
- **`us-treasury-fiscaldata-pp-cli u-s-government-financial-report insurance-amounts`** - Statements of Changes in Social Insurance Amounts: The Statement of Changes in Social Insurance Amounts (SCSIA) shows reasons for changes in the Statement of Social Insurance (SOSI) estimates between one current valuation period and the...
- **`us-treasury-fiscaldata-pp-cli u-s-government-financial-report long-term-projections`** - Statements of Long-Term Fiscal Projections: The Statement of Long-Term Fiscal Projections displays the present value of 75-year projections by major category of receipts and non-interest spending. It aids in the assessment of the federal...
- **`us-treasury-fiscaldata-pp-cli u-s-government-financial-report net-position`** - Statements of Operations and Changes in Net Position: The Statement of Operations and Changes in Net Position (SOCNP) reports the results of government operations, net operating costs, which includes the results of operations for funds...
- **`us-treasury-fiscaldata-pp-cli u-s-government-financial-report reconciliations`** - Reconciliations of Net Operating Cost and Budget Deficit: The Reconciliation of Net Operating Cost and Budget Deficit statement covers the reconciliation of the results of operations (net operating cost from the Statement of Operations and...
- **`us-treasury-fiscaldata-pp-cli u-s-government-financial-report social-insurance`** - Statements of Social Insurance: The Statement of Social Insurance (SOSI) provides long-range estimates that can be used to assess the financial condition of the most significant U.S. social insurance programs: Social Security, Medicare,...
- **`us-treasury-fiscaldata-pp-cli u-s-government-financial-report statement-net-cost`** - Statements of Net Cost: The Statement of Net Cost presents the net cost of government operations, including the operations related to funds from dedicated collections. Costs and earned revenues are categorized on the Statement of Net Cost...

### unemployment-trust-fund-yields

Unemployment Trust Fund: Quarterly Yields (Quarterly): Monthly balances for securities outstanding, principal outstanding, security group, and type for State and Local Government Series (SLGS) securities.

- **`us-treasury-fiscaldata-pp-cli unemployment-trust-fund-yields`** - Unemployment Trust Fund: Quarterly Yields: Current and historical yields earned each quarter from Unemployment Trust Funds from 1999 to the present.

### unemployment-trust-funds-report-selection

Unemployment Trust Fund Report Selection (Daily): Each report type contains the activity for the month, year, state and federal criteria selected.

- **`us-treasury-fiscaldata-pp-cli unemployment-trust-funds-report-selection utf-account-balances`** - Account Balances: Represents the monthly beginning and ending balances for Unemployment Trust Fund accounts from 2001 to the present.
- **`us-treasury-fiscaldata-pp-cli unemployment-trust-funds-report-selection utf-account-statement`** - Account Statement: Represents the stated value per share for Unemployment Trust Funds Account Statements from 2001 to the present.
- **`us-treasury-fiscaldata-pp-cli unemployment-trust-funds-report-selection utf-federal-activity-statement`** - Federal Activity Statement: Represents the stated value per share for Unemployment Trust Funds Federal Activity Statements from 2001 to the present.
- **`us-treasury-fiscaldata-pp-cli unemployment-trust-funds-report-selection utf-transaction-statement`** - Transaction Statement: Represents the stated value per share for Unemployment Trust Funds Transaction Statements from 2001 to the present.
- **`us-treasury-fiscaldata-pp-cli unemployment-trust-funds-report-selection utf-transaction-subtotals`** - Transaction Subtotals: Represents the monthly subtotals by transaction description code for Unemployment Trust Fund transactions from 2001 to the present.

### upcoming-auctions

Treasury Securities Upcoming Auctions Data (As Needed): This data provides a notification of what Treasury Marketable securities will be announced and or auctioned in the upcoming week.

- **`us-treasury-fiscaldata-pp-cli upcoming-auctions upcoming-auctions`** - Treasury Securities Upcoming Auctions: Provides data regarding the upcoming auctions on marketable Treasury securities. It includes information such as Security Type, Security Term, auction announcement date, auction date, and issue date.
- **`us-treasury-fiscaldata-pp-cli upcoming-auctions upcoming-auctions-v2`** - Treasury Securities Upcoming Auctions (Updated): Provides data regarding the upcoming auctions on marketable Treasury securities. It includes information such as Security Type, Security Term, auction announcement date, auction date, and...


### cash


- **`us-treasury-fiscaldata-pp-cli cash balance`** - Treasury General Account closing balance by day with the day-over-day change.


### catalog


- **`us-treasury-fiscaldata-pp-cli catalog fields`** - Field names, labels, data types and definitions for any table, looked up by API path or command name.


### debt


- **`us-treasury-fiscaldata-pp-cli debt change`** - Total public debt on one or two dates, with weekends and holidays snapped to the latest published record on or before each date, plus the dollar and percent change.

- **`us-treasury-fiscaldata-pp-cli debt limit`** - The statutory debt limit, the debt subject to it, and the remaining headroom from the Daily Treasury Statement.


### deficit


- **`us-treasury-fiscaldata-pp-cli deficit ytd`** - Fiscal year-to-date receipts, outlays and deficit next to the same months of the prior fiscal year.


### fx


- **`us-treasury-fiscaldata-pp-cli fx rate`** - The Treasury reporting exchange rate in effect for a currency on any date, optionally converting an amount to dollars.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`us-treasury-fiscaldata-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`us-treasury-fiscaldata-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`us-treasury-fiscaldata-pp-cli learnings list`** - Inspect taught rows
- **`us-treasury-fiscaldata-pp-cli learnings forget <query>`** - Undo a teach
- **`us-treasury-fiscaldata-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`us-treasury-fiscaldata-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`us-treasury-fiscaldata-pp-cli teach-pattern`** - Install a query/resource template up front
- **`us-treasury-fiscaldata-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `US_TREASURY_FISCALDATA_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `us-treasury-fiscaldata-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
us-treasury-fiscaldata-pp-cli catalog

# JSON for scripting and agents
us-treasury-fiscaldata-pp-cli catalog --json
# Filter to specific fields
us-treasury-fiscaldata-pp-cli catalog --json --select dataset_id,title,dataset_path

# Dry run — show the request without sending
us-treasury-fiscaldata-pp-cli catalog --dry-run

# Agent mode — JSON + compact + no prompts in one flag
us-treasury-fiscaldata-pp-cli catalog --agent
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
us-treasury-fiscaldata-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `us-treasury-fiscaldata-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/us-treasury-fiscaldata-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\us-treasury-fiscaldata-pp-cli\config.toml` on Windows; `--home`, `US_TREASURY_FISCALDATA_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `US_TREASURY_FISCALDATA_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `US_TREASURY_FISCALDATA_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **HTTP 404 Not Found on a query with --filter or --fields** — A field name is wrong; run catalog fields <table> to list valid names
- **Empty result for a weekend or holiday date** — Use --filter record_date:lte:<date> --sort=-record_date --page-size 1, or debt change which snaps automatically
- **Numbers come back as strings** — That is how the API returns them; intent commands parse them, or use --select to pick fields

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**treasury-fiscaldata-mcp**](https://github.com/jsconiers/treasury-fiscaldata-mcp) — Python
- [**fiscal-data-mcp**](https://github.com/QuantGeekDev/fiscal-data-mcp) — TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
