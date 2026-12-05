---
name: pp-us-treasury-fiscaldata
description: "Every U.S. Treasury Fiscal Data table as a command, plus answers like debt change, debt-limit headroom and FX as-of rates. Trigger phrases: `what is the national debt today`, `debt limit headroom`, `treasury exchange rate for`, `treasury general account balance`, `federal deficit so far this year`, `use us-treasury-fiscaldata`, `run us-treasury-fiscaldata-pp-cli`."
author: "Matt Van Horn"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - us-treasury-fiscaldata-pp-cli
    install:
      - kind: go
        bins: [us-treasury-fiscaldata-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/other/us-treasury-fiscaldata/cmd/us-treasury-fiscaldata-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/other/us-treasury-fiscaldata/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# U.S. Treasury Fiscal Data — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `us-treasury-fiscaldata-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install us-treasury-fiscaldata --cli-only
   ```
2. Verify: `us-treasury-fiscaldata-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/other/us-treasury-fiscaldata/cmd/us-treasury-fiscaldata-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Query national debt to the penny, exchange rates, interest rates, the Daily and Monthly Treasury Statements and the rest of the Fiscal Data catalog with the API's own filter, sort, fields and paging syntax. Intent commands such as debt change, debt limit, fx rate and deficit ytd handle the date snapping, string-number parsing and table quirks for you, and catalog fields shows valid field names before you filter.

## When to Use This CLI

Use this CLI for questions answered by U.S. Treasury Fiscal Data: the national debt on a date, debt-limit headroom, Treasury cash, deficits, interest rates on Treasury securities, auction results, savings bond rates and the Treasury reporting exchange rates. It covers every table in the Fiscal Data catalog.

## Anti-triggers

Do not use this CLI for:
- Market Treasury yields or yield curves (use FRED or the Treasury yield-curve data)
- Spending by agency or award (use USAspending)
- Forecasts or projections not published in Fiscal Data

## Unique Capabilities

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

## Command Reference

**average-interest-rates-treasury-securities** — Average Interest Rates on U.S. Treasury Securities (Monthly): Learn how average monthly interest rates on a variety of marketable and non-marketable U.S. Treasury securities have changed over time.

- `us-treasury-fiscaldata-pp-cli average-interest-rates-treasury-securities` — Average Interest Rates on U.S. Treasury Securities: Average interest rates for marketable and non-marketable securities.

**catalog** — Fiscal Data metadata catalog: every dataset, table, endpoint, update frequency, date coverage and field definitions

- `us-treasury-fiscaldata-pp-cli catalog` — List every Fiscal Data dataset with its tables, endpoints, date coverage and field definitions

**daily-government-account-series** — Government Account Series Daily Activity Summary (Daily): The Government Account Series (GAS) Daily Activity Summary dataset contains GAS securities activity amounts for specific federal government accounts, including trust funds. The GAS...

- `us-treasury-fiscaldata-pp-cli daily-government-account-series gas-daily-activity-totals` — Government Account Series Daily Activity Totals
- `us-treasury-fiscaldata-pp-cli daily-government-account-series gas-held-by-public-daily-activity` — Held by the Public Daily Activity
- `us-treasury-fiscaldata-pp-cli daily-government-account-series gas-intragov-holdings-daily-activity` — Intragovernmental Holdings Daily Activity

**daily-treasury-statement** — Daily Treasury Statement (DTS) (Daily): Get data on the daily cash and debt operations of the U.S. Treasury, including cash balance, deposits, and withdrawals; income tax refunds; and debt transactions.

- `us-treasury-fiscaldata-pp-cli daily-treasury-statement adjustment-public-debt-transactions-cash-basis` — Adjustment of Public Debt Transactions to Cash Basis
- `us-treasury-fiscaldata-pp-cli daily-treasury-statement debt-subject-to-limit` — Debt Subject to Limit
- `us-treasury-fiscaldata-pp-cli daily-treasury-statement deposits-withdrawals-operating-cash` — Deposits and Withdrawals of Operating Cash
- `us-treasury-fiscaldata-pp-cli daily-treasury-statement federal-tax-deposits` — Federal Tax Deposits: This table represents the breakdown of taxes that are received by the federal government.
- `us-treasury-fiscaldata-pp-cli daily-treasury-statement income-tax-refunds-issued` — Income Tax Refunds Issued: This table represents the breakdown of tax refunds by recipient (individual vs business)
- `us-treasury-fiscaldata-pp-cli daily-treasury-statement inter-agency-tax-transfers` — Inter-Agency Tax Transfers
- `us-treasury-fiscaldata-pp-cli daily-treasury-statement operating-cash-balance` — Operating Cash Balance: This table represents the Treasury General Account balance.
- `us-treasury-fiscaldata-pp-cli daily-treasury-statement public-debt-transactions` — Public Debt Transactions: This table represents the issues and redemption of marketable and nonmarketable securities.
- `us-treasury-fiscaldata-pp-cli daily-treasury-statement short-term-cash-investments` — Short-Term Cash Investments: This table represents the amount Treasury has in short-term cash investments.

**debt-to-the-penny** — Debt to the Penny (Daily): Total outstanding debt of the U.S. government reported daily. Includes a breakout of intragovernmental holdings (federal debt held by U.S. government) and debt held by the public (federal debt held by entities...

- `us-treasury-fiscaldata-pp-cli debt-to-the-penny` — Debt to the Penny: Outstanding U.S. debt on a daily basis.

**delinquent-debt-referral-compliance** — 120 Day Delinquent Debt Referral Compliance Report (Quarterly): Tracking federal agency compliance with DATA Act requirements on referring delinquent debt and the number of eligible and referred debts quarterly.

- `us-treasury-fiscaldata-pp-cli delinquent-debt-referral-compliance` — 120 Day Delinquent Debt Referral Compliance Report

**electronic-securities-transactions** — Electronic Securities Transactions (Monthly): Data on monthly sales, incoming transfers, redemptions, amount outstanding, and number of accounts in TreasuryDirect.

- `us-treasury-fiscaldata-pp-cli electronic-securities-transactions securities-accounts` — Accounts: Securities Issued in TreasuryDirect
- `us-treasury-fiscaldata-pp-cli electronic-securities-transactions securities-c-of-i` — Certificates of Indebtedness: Securities Issued In TreasuryDirect
- `us-treasury-fiscaldata-pp-cli electronic-securities-transactions securities-conversions` — Conversions of Paper Savings Bonds: Securities Issued in TreasuryDirect
- `us-treasury-fiscaldata-pp-cli electronic-securities-transactions securities-outstanding` — Outstanding: Securities Issued in TreasuryDirect
- `us-treasury-fiscaldata-pp-cli electronic-securities-transactions securities-redemptions` — Redemptions: Securities Issued in TreasuryDirect
- `us-treasury-fiscaldata-pp-cli electronic-securities-transactions securities-sales` — Sales: Securities Issued in TreasuryDirect: Sales provides gross sales, returns, net sales
- `us-treasury-fiscaldata-pp-cli electronic-securities-transactions securities-sales-term` — Sales by Term: Securities Issued in TreasuryDirect
- `us-treasury-fiscaldata-pp-cli electronic-securities-transactions securities-transfers` — Transfers of Marketable Securities: Securities Issued In TreasuryDirect

**fbp-distribution-transaction-data** — Federal Borrowings Program Distribution and Transaction Data (Daily): U.S. Treasury loans and interest receivable balances associated with each individual borrowing agency's expenditure Treasury Account Symbol.

- `us-treasury-fiscaldata-pp-cli fbp-distribution-transaction-data fbp-balances` — Balances
- `us-treasury-fiscaldata-pp-cli fbp-distribution-transaction-data fbp-future-dated-transactions` — Future-Dated Transactions: This table contains other principal and accrued interest outstanding

**fbp-interest-on-uninvested-funds** — Federal Borrowings Program: Interest on Uninvested Funds (Quarterly): A quarterly report containing interest balances associated with Treasury's Credit Reform: Interest Paid on Uninvested Funds account.

- `us-treasury-fiscaldata-pp-cli fbp-interest-on-uninvested-funds` — Federal Borrowings Program: Interest on Uninvested Funds

**fbp-summary-general-ledger-balances-report** — Federal Borrowings Program: Summary General Ledger Balances Report (Monthly): A monthly summary report containing outstanding principal debt and related interest balances for all borrowing accounts.

- `us-treasury-fiscaldata-pp-cli fbp-summary-general-ledger-balances-report fbp-gl-borrowing-balances` — Summary General Ledger Borrowing Balances
- `us-treasury-fiscaldata-pp-cli fbp-summary-general-ledger-balances-report fbp-gl-repay-advance-balances` — Summary General Ledger Repayable Advance Balances

**fed-credit-similar-maturity-rates** — Federal Credit Similar Maturity Rates (Annually): Annual rates for outstanding fixed-rate Treasury securities, categorized on the basis of their remaining maturity.

- `us-treasury-fiscaldata-pp-cli fed-credit-similar-maturity-rates` — Federal Credit Similar Maturity Rates

**federal-investments-program-principal-outstanding** — Federal Investments Program: Principal Outstanding (Monthly): All securities held by type of security and for each Government Account Series Investment agency.

- `us-treasury-fiscaldata-pp-cli federal-investments-program-principal-outstanding fip-principal-outstanding-table1` — Principal Outstanding
- `us-treasury-fiscaldata-pp-cli federal-investments-program-principal-outstanding fip-principal-outstanding-table2` — Total Outstanding Inflation Compensation: This table provides inflation compensation (accrued)

**federal-investments-program-statement-of-account** — Federal Investments Program: Statement of Account (Monthly): Statement of Account provides monthly reports specifying the security holdings as of the end of each month and all transaction activity during that month for each individual...

- `us-treasury-fiscaldata-pp-cli federal-investments-program-statement-of-account fip-statement-of-account-table1` — CARS Reporting
- `us-treasury-fiscaldata-pp-cli federal-investments-program-statement-of-account fip-statement-of-account-table2` — Account Position Summary
- `us-treasury-fiscaldata-pp-cli federal-investments-program-statement-of-account fip-statement-of-account-table3` — Transaction Detail: This table provides transition details for a specific account statement number.

**fip-interest-cost-by-fund** — Federal Investments Program: Interest Cost by Fund (Monthly): Premiums, discounts, accrued interest, interest payments, and inflation compensation for all federal investment accounts.

- `us-treasury-fiscaldata-pp-cli fip-interest-cost-by-fund` — Federal Investments Program: Interest Cost by Fund: A monthly summary report containing premiums, discounts

**frn-daily-indexes** — FRN Daily Indexes (Monthly): Floating Rate Notes are issued by the U.S. Treasury. For floating rate notes, the index is the highest accepted discount rate on 13-week bills determined by Treasury auctions of those securities. We auction the...

- `us-treasury-fiscaldata-pp-cli frn-daily-indexes frn-daily-indexes` — FRN Daily Indexes: The FRN Daily Indexes dataset provides data on Floating Rate Notes.
- `us-treasury-fiscaldata-pp-cli frn-daily-indexes frn-daily-indexes-v2` — FRN Daily Indexes (Updated): The FRN Daily Indexes dataset provides data on Floating Rate Notes.

**gift-contributions-reduce-debt-held-by-public** — Gift Contributions to Reduce the Public Debt (Monthly): This dataset provides the monthly total of gift contributions received by the U.S. Treasury that were donated to reduce the public debt. These donations can include money, outstanding...

- `us-treasury-fiscaldata-pp-cli gift-contributions-reduce-debt-held-by-public` — Gift Contributions to Reduce the Public Debt

**historical-debt-outstanding** — Historical Debt Outstanding (Annually): Summarizes the U.S. government's total outstanding debt at the end of each fiscal year from 1789 to the current year.

- `us-treasury-fiscaldata-pp-cli historical-debt-outstanding` — Historical Debt Outstanding: U.S. debt outstanding at the end of each fiscal year.

**i-bonds-interest-rates** — I Bonds Interest Rates (Semi-Annually): The I Bonds Rates Table contains all fixed rates, inflation rates, and composite rates for all Series I savings bonds issued.

- `us-treasury-fiscaldata-pp-cli i-bonds-interest-rates` — I Bonds Interest Rates Table: The I Bonds Interest Rates Table contains all fixed rates, inflation rates

**interest-expense-debt-outstanding** — Interest Expense on the Public Debt Outstanding (Monthly): This dataset shows how much the U.S. government pays in interest on its debt. Amount values are provided for the current month and the fiscal year-to-date.

- `us-treasury-fiscaldata-pp-cli interest-expense-debt-outstanding` — Interest Expense on the Public Debt Outstanding

**judgment-fund-report-to-congress** — Judgment Fund: Annual Report to Congress (Annually): Listing of payments made through the Judgment Fund including the amount paid out, judgment type, legal representatives, agency, and associated costs.

- `us-treasury-fiscaldata-pp-cli judgment-fund-report-to-congress` — Judgment Fund: Annual Report to Congress

**monthly-statement-public-debt** — U.S. Treasury Monthly Statement of the Public Debt (MSPD) (Monthly): High-level information on the federal government's outstanding debts, holdings, and the statutory debt limit. Data is reported monthly.

- `us-treasury-fiscaldata-pp-cli monthly-statement-public-debt mspd-table-1` — Summary of Treasury Securities Outstanding
- `us-treasury-fiscaldata-pp-cli monthly-statement-public-debt mspd-table-2` — Statutory Debt Limit
- `us-treasury-fiscaldata-pp-cli monthly-statement-public-debt mspd-table-3` — Detail of Treasury Securities Outstanding
- `us-treasury-fiscaldata-pp-cli monthly-statement-public-debt mspd-table-3-market` — Detail of Marketable Treasury Securities Outstanding: A table that shows in detail by CUSIP, interest rate
- `us-treasury-fiscaldata-pp-cli monthly-statement-public-debt mspd-table-3-nonmarket` — Detail of Non-Marketable Treasury Securities Outstanding
- `us-treasury-fiscaldata-pp-cli monthly-statement-public-debt mspd-table-4` — Historical Data: A table that shows the historical breakdown of the Debt Held by the Public
- `us-treasury-fiscaldata-pp-cli monthly-statement-public-debt mspd-table-5` — Holdings of Treasury Securities in Stripped Form: A table that shows in detail by CUSIP, the interest rate

**monthly-treasury-statement** — Monthly Treasury Statement (MTS) (Monthly): The Monthly Treasury Statement (MTS) dataset provides information on receipts and outlays of the Federal Government.

- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-distributed-offsetting-receipts` — Monthly Distributed Offsetting Receipts
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-receipts-outlays-deficit-surplus` — Monthly Receipts Outlays and Deficit/Surplus Amounts: This series of monthly amounts contains total receipts
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-1` — Summary of Receipts, Outlays, and the Deficit/Surplus of the U.S.
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-2` — Summary of Budget and Off-Budget Results and Financing of the U.S.
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-3` — Summary of Receipts and Outlays of the U.S.
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-4` — Receipts of the U.S.
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-5` — Outlays of the U.S.
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-5m` — Receipts Offset Against Outlays
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-6` — Means of Financing the Deficit or Disposition of Surplus by the U.S.
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-6a` — Analysis of Change in Excess of Liabilities of the U.S.
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-6b` — Securities Issued by Federal Agencies Under Special Financing Authorities
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-6c` — Federal Agency Borrowing Financed Through the Issue of Treasury Securities
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-6d` — Investments of Federal Government Accounts in Federal Securities
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-6e` — Guaranteed and Direct Loan Financing, Net Activity
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-7` — Receipts and Outlays of the U.S.
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-8` — Trust Fund Impact on Budget Results and Investment Holdings
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-9` — Summary of Receipts by Source, and Outlays by Function of the U.S.
- `us-treasury-fiscaldata-pp-cli monthly-treasury-statement mts-table-9-outlays-functions-subfunctions` — Summary of Outlays by Function and Subfunction of the U.S.

**qtcb-historical-interest-rates** — Historical Qualified Tax Credit Bond Interest Rates (Daily (Discontinued)): Archive of historical interest rates for Qualified Tax Credit Bonds (QTCB) through January 29, 2018. QTCBs are no longer being issued.

- `us-treasury-fiscaldata-pp-cli qtcb-historical-interest-rates` — Historical Qualified Tax Credit Bond Interest Rates: Historical interest rate, term to maturity

**receipts-by-department** — Receipts by Department (Annually): The Receipts by Department dataset contains receipt amounts categorized by agency identifier and account symbols.

- `us-treasury-fiscaldata-pp-cli receipts-by-department` — Receipts by Department

**record-setting-auction-data** — Record-Setting Treasury Securities Auction Data (As Needed): Record highs and lows from Treasury securities auctions, including rates and yields, offers, security type and term, and the date of the record-setting auction.

- `us-treasury-fiscaldata-pp-cli record-setting-auction-data` — Record-Setting Auction: Rates, yields, offering, and auction dates of record high and low Treasury Bills, Notes, Bonds

**redemption-tables** — Accrual Savings Bonds Redemption Tables (Discontinued) (Semi-Annually (Discontinued)): This dataset contains monthly tables that list the redemption value, interest earned, and yield of accrual savings bonds issued as far back as 1941....

- `us-treasury-fiscaldata-pp-cli redemption-tables` — Redemption Tables: The Redemption Tables dataset contains monthly tables that list the redemption value, interest earned

**revenue-collections-management** — U.S. Government Revenue Collections (Daily): Daily overview of federal revenue collections such as income tax deposits, customs duties, fees for government service, fines, and loan repayments.

- `us-treasury-fiscaldata-pp-cli revenue-collections-management` — U.S.

**savings-bond-value-files** — Savings Bonds Value Files (Semi-Annually): Developer-friendly plaintext version of Accrual Savings Bonds Redemption Tables information that uses encoded strings to denote redemption value at different times. This dataset is meant for...

- `us-treasury-fiscaldata-pp-cli savings-bond-value-files` — Savings Bonds Value Files

**savings-bonds-issues-redemptions-maturities-by-series** — U.S. Treasury Savings Bonds: Issues, Redemptions, and Maturities by Series (Monthly): Number of Treasury savings bonds that are issued, redeemed, or outstanding in a given month, broken down by savings bond series type and maturity.

- `us-treasury-fiscaldata-pp-cli savings-bonds-issues-redemptions-maturities-by-series savings-bonds-mud` — Matured Unredeemed Debt
- `us-treasury-fiscaldata-pp-cli savings-bonds-issues-redemptions-maturities-by-series savings-bonds-pcs` — Piece Information by Series: Total number of savings bonds by series issued
- `us-treasury-fiscaldata-pp-cli savings-bonds-issues-redemptions-maturities-by-series savings-bonds-report` — Paper Savings Bonds Issues, Redemptions, and Maturities by Series: For each series of Treasury savings bonds

**savings-bonds-securities** — Savings Bonds Securities Sold (Discontinued) (Monthly (Discontinued)): Number of non-marketable savings bonds that have been sold and their value, reported each month. This dataset also contains information about the interest rates and...

- `us-treasury-fiscaldata-pp-cli savings-bonds-securities` — Savings Bonds Securities: Statistics on sold, redeemed, outstanding, and interest rates of non-marketable savings bonds.

**schedules-federal-debt** — Schedules of Federal Debt (Monthly): Monthly and fiscal year-to-date increases and decreases in federal debt. The data is broken out by debt holder type, principal, interest, and premiums/discounts.

- `us-treasury-fiscaldata-pp-cli schedules-federal-debt schedules-fed-debt` — Schedules of Federal Debt by Month
- `us-treasury-fiscaldata-pp-cli schedules-federal-debt schedules-fed-debt-fytd` — Schedules of Federal Debt, Fiscal Year-to-Date

**schedules-federal-debt-daily** — Schedules of Federal Debt by Day (Daily): Daily activity of federal debt. The data is broken out by Held by the Public and Intragovernmental Debt Holdings amounts.

- `us-treasury-fiscaldata-pp-cli schedules-federal-debt-daily schedules-fed-debt-daily-activity` — Daily Activity : The Daily Activity Table provides daily changes in federal debt.
- `us-treasury-fiscaldata-pp-cli schedules-federal-debt-daily schedules-fed-debt-daily-summary` — Daily Summary: The Daily Activity Table provides daily federal debt balances.

**slgs-daily-rate-table** — State and Local Government Series (SLGS) Daily Rate Table (Daily): Interest rates for time deposit securities with a maturity of one month up to 40 years and a daily rate for demand deposits.

- `us-treasury-fiscaldata-pp-cli slgs-daily-rate-table slgs-demand-deposit-rates` — Demand Deposit Rate: The Demand Deposit Rate table provides daily rates for demand deposit securities.
- `us-treasury-fiscaldata-pp-cli slgs-daily-rate-table slgs-time-deposit-rates` — Time Deposit Rate: The Time Deposit Rate table provides daily rates for time deposit securities based on security life.

**slgs-securities** — State and Local Government Series Securities (Non-Marketable) (Daily): Information about non-marketable State and Local Government Securities that have been sold, their value, and their timeline to maturity.

- `us-treasury-fiscaldata-pp-cli slgs-securities` — State and Local Government Series Securities (Non-Marketable): Recap of State and Local Government Series (SLGS)

**slgs-securities-program-stats** — Monthly State and Local Government Series (SLGS) Securities Program (Monthly): Monthly balances for securities outstanding and principal outstanding for State and Local Government Series (SLGS) securities.

- `us-treasury-fiscaldata-pp-cli slgs-securities-program-stats` — Monthly State and Local Government Series (SLGS) Securities Program

**ssa-title-xii-advance-activities** — Advances to State Unemployment Funds (Social Security Act Title XII) (Daily): Data on how much the states are borrowing from the Federal Unemployment Trust Fund in order to pay unemployment benefits.

- `us-treasury-fiscaldata-pp-cli ssa-title-xii-advance-activities` — Advances to State Unemployment Funds (Social Security Act Title XII)

**status-report-government-gold-reserve** — U.S. Treasury-Owned Gold (Monthly): Information on the amount of gold that is available across various U.S. Treasury-maintained locations, as well as data on the weight and book value of these gold reserves.

- `us-treasury-fiscaldata-pp-cli status-report-government-gold-reserve` — U.S. Treasury-Owned Gold: The amount of gold the U.S. Treasury holds in both weight and value.

**tips-cpi-data** — TIPS and CPI Data (Monthly): Treasury Inflation Protected Securities (TIPS) issued by the U.S. Treasury and Consumer Price Index (CPI) numbers released by the Bureau of Labor Statistics (BLS).

- `us-treasury-fiscaldata-pp-cli tips-cpi-data tips-cpi-data-detail` — Reference CPI Numbers and Daily Index Ratios Details Table
- `us-treasury-fiscaldata-pp-cli tips-cpi-data tips-cpi-data-detail-v2` — Reference CPI Numbers and Daily Index Ratios Details Table (Updated)
- `us-treasury-fiscaldata-pp-cli tips-cpi-data tips-cpi-data-summary` — Reference CPI Numbers and Daily Index Ratios Summary Table
- `us-treasury-fiscaldata-pp-cli tips-cpi-data tips-cpi-data-summary-v2` — Reference CPI Numbers and Daily Index Ratios Summary Table (Updated)

**top-treasury-offset-program** — Treasury Offset Program (TOP) (Monthly): This dataset shows how Treasury offsets federal payments, such as tax refunds, to pay off delinquent debts such as unpaid child support.

- `us-treasury-fiscaldata-pp-cli top-treasury-offset-program` — Treasury Offset Program: Provides delinquent debt collections by Treasury Offset Program via Federal and state programs.

**treasury-bulletin** — Treasury Bulletin (Quarterly): Machine readable data of select Treasury Bulletin tables. These tables include those located within the Fiscal Service Operations (FFO-5 and FFO-6), ownership of federal securities, U.S. currency and coin...

- `us-treasury-fiscaldata-pp-cli treasury-bulletin esf1-balances` — ESF-1 - Balances: The Exchange Stabilization Fund Balances (ESF-1) table presents the assets, liabilities
- `us-treasury-fiscaldata-pp-cli treasury-bulletin esf2-statement-net-cost` — ESF-2 - Statement of Net Cost: The Exchange Stabilization Fund Statement of Net Cost (ESF-2)
- `us-treasury-fiscaldata-pp-cli treasury-bulletin fcp1-weekly-report-major-market-participants` — FCP-1 - Weekly Report of Major Market Participants
- `us-treasury-fiscaldata-pp-cli treasury-bulletin fcp2-monthly-report-major-market-participants` — FCP-2 - Monthly Report of Major Market Participants
- `us-treasury-fiscaldata-pp-cli treasury-bulletin fcp3-quarterly-report-large-market-participants` — FCP-3 - Quarterly Report of Large Market Participants
- `us-treasury-fiscaldata-pp-cli treasury-bulletin ffo5-internal-revenue-by-state` — FFO-5 - Internal Revenue Receipts by State
- `us-treasury-fiscaldata-pp-cli treasury-bulletin ffo6-customs-border-protection-collections` — FFO-6 - Customs and Border Protection Collection of Duties, Taxes, and Fees by Districts and Ports
- `us-treasury-fiscaldata-pp-cli treasury-bulletin ofs1-distribution-federal-securities-class-investors-type-issues` — OFS-1 - Distribution of Federal Securities by Class of Investors and Type of Issues
- `us-treasury-fiscaldata-pp-cli treasury-bulletin ofs2-estimated-ownership-treasury-securities` — OFS-2 - Estimated Ownership of U.S. Treasury Securities: The Estimated Ownership of U.S.
- `us-treasury-fiscaldata-pp-cli treasury-bulletin pdo1-offerings-regular-weekly-treasury-bills` — PDO-1 - Offerings of Regular Weekly Treasury Bills
- `us-treasury-fiscaldata-pp-cli treasury-bulletin pdo2-offerings-marketable-securities-other-regular-weekly-treasury-bills` — PDO-2 - Offerings of Marketable Securities Other than Regular Weekly Treasury Bills
- `us-treasury-fiscaldata-pp-cli treasury-bulletin uscc1-amounts-outstanding-circulation` — USCC-1 - Amounts Outstanding and in Circulation
- `us-treasury-fiscaldata-pp-cli treasury-bulletin uscc2-amounts-outstanding-circulation` — USCC-2 - Amounts Outstanding and in Circulation

**treasury-bulletin-trust-funds** — Treasury Bulletin: Trust Fund Reports (Annually): Machine readable data of the Treasury Bulletin Trust Fund Reports.

- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds agriculture-disaster-relief-trust-fund-expected` — Agriculture Disaster Relief Trust Fund Expected Condition and Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds agriculture-disaster-relief-trust-fund-results` — Agriculture Disaster Relief Trust Fund Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds airport-airway-trust-fund-expected` — Airport and Airway Trust Fund Expected Condition and Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds airport-airway-trust-fund-results` — Airport and Airway Trust Fund Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds black-lung-disability-trust-fund-expected` — Black Lung Disability Trust Fund Expected Condition and Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds black-lung-disability-trust-fund-results` — Black Lung Disability Trust Fund Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds harbor-maintenance-trust-fund-expected` — Harbor Maintenance Trust Fund Expected Condition and Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds harbor-maintenance-trust-fund-results` — Harbor Maintenance Trust Fund Results of Operation
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds hazardous-substance-superfund-expected` — Hazardous Substance Superfund Expected Condition and Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds hazardous-substance-superfund-results` — Hazardous Substance Superfund Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds highway-trust-fund` — Highway Trust Fund: The Highway Trust Fund table contains commitment, cash balance, unfunded authorizations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds highway-trust-fund-expected` — Highway Trust Fund Expected Condition and Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds highway-trust-fund-results` — Highway Trust Fund Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds inland-waterways-trust-fund-expected` — Inland Waterways Trust Fund Expected Condition and Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds inland-waterways-trust-fund-results` — Inland Waterways Trust Fund Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds leaking-underground-storage-tank-trust-fund-expected` — Leaking Underground Storage Tank Trust Fund Expected Condition and Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds leaking-underground-storage-tank-trust-fund-results` — Leaking Underground Storage Tank Trust Fund Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds nuclear-waste-fund-results` — Nuclear Waste Fund Results of Operations: The Nuclear Waste Fund Results of Operations table contains receipt, transfer
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds oil-spill-liability-trust-fund-expected` — Oil Spill Liability Trust Fund Expected Condition and Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds oil-spill-liability-trust-fund-results` — Oil Spill Liability Trust Fund Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds patient-centered-outcomes-research-trust-fund-expected` — Patient Centered Outcomes Research Trust Fund Expected Condition and Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds patient-centered-outcomes-research-trust-fund-results` — Patient Centered Outcomes Research Trust Fund Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds reforestation-trust-fund-expected` — Reforestation Trust Fund Expected Condition and Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds reforestation-trust-fund-results` — Reforestation Trust Fund Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds sport-fish-restoration-boating-trust-fund-expected` — Sport Fish Restoration and Boating Trust Fund Sport Fish Expected Cond.
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds sport-fish-restoration-boating-trust-fund-results` — Sport Fish Restoration and Boating Trust Fund Sport Fish Restoration Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds uranium-enrichment-decontamination-decommissioning-fund-expected` — Uranium Enrichment Decontamination and Decommissioning Fund Expected Cond.
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds uranium-enrichment-decontamination-decommissioning-fund-results` — Uranium Enrichment Decontamination and Decommissioning Fund Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds us-victims-state-sponsored-terrorism-fund-expected` — United States Victims of State Sponsored Terrorism Fund Expected Condition and Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds us-victims-state-sponsored-terrorism-fund-results` — United States Victims of State Sponsored Terrorism Fund Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds vaccine-injury-compensation-trust-fund-expected` — Vaccine Injury Compensation Trust Fund Expected Condition and Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds vaccine-injury-compensation-trust-fund-results` — Vaccine Injury Compensation Trust Fund Results of Operations
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds wool-research-development-promotion-trust-fund-expected` — Wool Research, Development, and Promotion Trust Fund Expected Condition and Results of Operations: The Wool Research
- `us-treasury-fiscaldata-pp-cli treasury-bulletin-trust-funds wool-research-development-promotion-trust-fund-results` — Wool Research, Development, and Promotion Trust Fund Results of Operations: The Wool Research, Development

**treasury-certified-interest-rates-annual** — Treasury Certified Interest Rates: Annual Certification (Annually): Interest rates certified by the U.S. Department of the Treasury for various statutory purposes.

- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-1` — Range of Maturities: The Rang of Maturities table shows average market yields on Treasury securities
- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-2` — Small Reclamation Project Act: Public Law 89-553, Section 5(c), approved September 2, 1966
- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-3` — U.S. Army Corps of Engineers: The U.S.
- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-4` — Bureau of Reclamation
- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-5` — Mid-Dakota Rural Water System Act: Public Law 102-575, Title XIX - Mid-Dakota Rural Water System Act of 1992
- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-6` — Merchant Marine Act
- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-7` — Other Specific Legislation - Calendar Year
- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-8` — Other Specific Legislation - Fiscal Year
- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-annual tcir-annual-table-9` — Power Marketing Administration

**treasury-certified-interest-rates-monthly** — Treasury Certified Interest Rates: Monthly Certification (Monthly): Interest rates certified by the U.S. Department of the Treasury for various statutory purposes, including treasury loans.

- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-monthly tcir-monthly-table-1` — Month Year Specific Maturities
- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-monthly tcir-monthly-table-2` — Month Year Range of Maturities
- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-monthly tcir-monthly-table-3` — Month Year Other Treasury Borrowing Authorities
- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-monthly tcir-monthly-table-4` — Month Year Guam Development Fund Act
- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-monthly tcir-monthly-table-5` — Month Year Department of Defense Arms Export Control Act: For the Department of Defense Arms Export Control Act table
- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-monthly tcir-monthly-table-6` — Month Year Other Specific Legislation

**treasury-certified-interest-rates-quarterly** — Treasury Certified Interest Rates: Quarterly Certification (Quarterly): Interest rates certified by the U.S. Department of the Treasury for various statutory purposes.

- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-quarterly tcir-quarterly-table-1` — Interest Rates for the Reclamation Reform Act of 1982: The Reclamation Reform Act (RRA)
- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-quarterly tcir-quarterly-table-2a` — Interest Rates for Specific Legislation 1
- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-quarterly tcir-quarterly-table-2b` — Interest Rates for Specific Legislation 2
- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-quarterly tcir-quarterly-table-3` — Interest Rates for National Consumer Cooperative Bank

**treasury-certified-interest-rates-semiannual** — Treasury Certified Interest Rates: Semi-Annual Certification (Semi-Annually): Interest rates certified by the U.S. Department of the Treasury for various statutory purposes.

- `us-treasury-fiscaldata-pp-cli treasury-certified-interest-rates-semiannual` — Semi-Annual Interest Rate Certification

**treasury-managed-accounts** — Treasury Managed Accounts (Quarterly): Balances of Contract Disputes Receivables, No FEAR Act Receivables, and Unclaimed Money for Treasury Managed Accounts.

- `us-treasury-fiscaldata-pp-cli treasury-managed-accounts tma-contract-disputes` — Contract Disputes Receivables
- `us-treasury-fiscaldata-pp-cli treasury-managed-accounts tma-no-fear` — No FEAR Act Receivables
- `us-treasury-fiscaldata-pp-cli treasury-managed-accounts tma-unclaimed-money` — Unclaimed Money: The Unclaimed Money table provides the 20X6133 (unclaimed moneys)

**treasury-report-on-receivables** — Treasury Report on Receivables (TROR) (Quarterly): The Treasury Report on Receivables and Debt Collection Activities (TROR) is the federal government's primary means for collecting data on the status of non-tax receivables (delinquent and...

- `us-treasury-fiscaldata-pp-cli treasury-report-on-receivables` — Treasury Report on Receivables Full Data: The Treasury Report on Receivables and Debt Collection Activities (TROR)

**treasury-reporting-rates-exchange** — Treasury Reporting Rates of Exchange (Quarterly): Exchange rate information for foreign currencies and their U.S. dollar equivalents, updated quarterly.

- `us-treasury-fiscaldata-pp-cli treasury-reporting-rates-exchange rates-of-exchange` — Treasury Reporting Rates of Exchange: Exchange rate of foreign currencies to the U.S. dollar for reporting.
- `us-treasury-fiscaldata-pp-cli treasury-reporting-rates-exchange rates-of-exchange-source` — Treasury Reporting Rates of Exchange Source: Exchange rate of foreign currencies to the U.S. dollar for reporting.

**treasury-securities-auctions-data** — Treasury Securities Auctions Data (As Needed): U.S. Marketable Treasury securities that are sold to the public through the Treasury auction process.

- `us-treasury-fiscaldata-pp-cli treasury-securities-auctions-data auctions-query` — Treasury Securities Auctions Data
- `us-treasury-fiscaldata-pp-cli treasury-securities-auctions-data treasury-securities-auctions-v2` — Treasury Securities Auctions Data (Updated)

**treasury-securities-buybacks** — Treasury Securities Buybacks (As Needed): The Treasury Securities Buybacks dataset contains data related to the U.S. Treasury buyback operations.

- `us-treasury-fiscaldata-pp-cli treasury-securities-buybacks buybacks-operations` — Buybacks Operations
- `us-treasury-fiscaldata-pp-cli treasury-securities-buybacks buybacks-security-details` — Security Details: The Security Details table contains the details of Treasury securities for each buyback operation.

**u-s-government-financial-report** — Financial Report of the U.S. Government (Annually): Machine-readable data for the U.S. government’s annual financial statements that provide a comprehensive view of federal government finances.

- `us-treasury-fiscaldata-pp-cli u-s-government-financial-report balance-sheets` — Balance Sheets: The Balance Sheet provides an overview of the government's assets, liabilities
- `us-treasury-fiscaldata-pp-cli u-s-government-financial-report cash-balance` — Statements of Changes in Cash Balance from Budget and Other Activities
- `us-treasury-fiscaldata-pp-cli u-s-government-financial-report insurance-amounts` — Statements of Changes in Social Insurance Amounts: The Statement of Changes in Social Insurance Amounts (SCSIA)
- `us-treasury-fiscaldata-pp-cli u-s-government-financial-report long-term-projections` — Statements of Long-Term Fiscal Projections
- `us-treasury-fiscaldata-pp-cli u-s-government-financial-report net-position` — Statements of Operations and Changes in Net Position: The Statement of Operations and Changes in Net Position (SOCNP)
- `us-treasury-fiscaldata-pp-cli u-s-government-financial-report reconciliations` — Reconciliations of Net Operating Cost and Budget Deficit
- `us-treasury-fiscaldata-pp-cli u-s-government-financial-report social-insurance` — Statements of Social Insurance: The Statement of Social Insurance (SOSI)
- `us-treasury-fiscaldata-pp-cli u-s-government-financial-report statement-net-cost` — Statements of Net Cost: The Statement of Net Cost presents the net cost of government operations

**unemployment-trust-fund-yields** — Unemployment Trust Fund: Quarterly Yields (Quarterly): Monthly balances for securities outstanding, principal outstanding, security group, and type for State and Local Government Series (SLGS) securities.

- `us-treasury-fiscaldata-pp-cli unemployment-trust-fund-yields` — Unemployment Trust Fund: Quarterly Yields

**unemployment-trust-funds-report-selection** — Unemployment Trust Fund Report Selection (Daily): Each report type contains the activity for the month, year, state and federal criteria selected.

- `us-treasury-fiscaldata-pp-cli unemployment-trust-funds-report-selection utf-account-balances` — Account Balances
- `us-treasury-fiscaldata-pp-cli unemployment-trust-funds-report-selection utf-account-statement` — Account Statement
- `us-treasury-fiscaldata-pp-cli unemployment-trust-funds-report-selection utf-federal-activity-statement` — Federal Activity Statement
- `us-treasury-fiscaldata-pp-cli unemployment-trust-funds-report-selection utf-transaction-statement` — Transaction Statement
- `us-treasury-fiscaldata-pp-cli unemployment-trust-funds-report-selection utf-transaction-subtotals` — Transaction Subtotals

**upcoming-auctions** — Treasury Securities Upcoming Auctions Data (As Needed): This data provides a notification of what Treasury Marketable securities will be announced and or auctioned in the upcoming week.

- `us-treasury-fiscaldata-pp-cli upcoming-auctions upcoming-auctions` — Treasury Securities Upcoming Auctions: Provides data regarding the upcoming auctions on marketable Treasury securities.
- `us-treasury-fiscaldata-pp-cli upcoming-auctions upcoming-auctions-v2` — Treasury Securities Upcoming Auctions (Updated)


**cash**


- `us-treasury-fiscaldata-pp-cli cash balance` — Treasury General Account closing balance by day with the day-over-day change.


**catalog**


- `us-treasury-fiscaldata-pp-cli catalog fields` — Field names, labels, data types and definitions for any table, looked up by API path or command name.


**debt**


- `us-treasury-fiscaldata-pp-cli debt change` — Total public debt on one or two dates, with weekends and holidays snapped to the latest published record on or before each date, plus the dollar and percent change.

- `us-treasury-fiscaldata-pp-cli debt limit` — The statutory debt limit, the debt subject to it, and the remaining headroom from the Daily Treasury Statement.


**deficit**


- `us-treasury-fiscaldata-pp-cli deficit ytd` — Fiscal year-to-date receipts, outlays and deficit next to the same months of the prior fiscal year.


**fx**


- `us-treasury-fiscaldata-pp-cli fx rate` — The Treasury reporting exchange rate in effect for a currency on any date, optionally converting an amount to dollars.




### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
us-treasury-fiscaldata-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching runnable command. Curated features and promoted commands keep their descriptions as ranking boosts, and an exact command path or name outranks a fuzzy match. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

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

## Auth Setup

No authentication required.

Run `us-treasury-fiscaldata-pp-cli doctor` to verify setup.

## Agent Mode

Add `--agent` to any command. Expands to: `--json --compact --no-input --no-color`.

Global format flags share one contract on promoted, novel, sync, and `--deliver` paths:

- `--json` — one JSON document on stdout (sync progress events go to stderr)
- `--compact` — keep identity/status/timestamp fields; does not change the document vs stream shape
- `--csv` / `--plain` — tabular rows (collection envelopes unwrap to the row array). `--csv` prefixes `'` on a cell or header key that starts with `=`, `+`, `-`, `@`, tab, CR, or LF (fullwidth `＝＋－＠` too) so a spreadsheet does not run it as a formula; a plain signed number such as `-5` or `+2.5e3` is unchanged.
- `--quiet` — one identity value per row, no envelope

- **Pipeable** — JSON on stdout, errors on stderr
- **Filterable** — `--select` keeps a subset of fields. Dotted paths descend into nested structures; arrays traverse element-wise. Critical for keeping context small on verbose APIs:

  ```bash
  us-treasury-fiscaldata-pp-cli catalog --agent --select dataset_id,title,dataset_path
  ```
- **Previewable** — `--dry-run` shows the request without sending. A completed dry run exits 0 with `"success": true` and `"dry_run": true` and no HTTP `status`; validation failures still exit non-zero with `"success": false`.
- **Offline-friendly** — sync/search commands can use the local SQLite store when available
- **Non-interactive** — never prompts, every input is a flag
- **Read-only** — do not use this CLI for create, update, delete, publish, comment, upvote, invite, order, send, or other mutating requests

### Response envelope

Commands that read from the local store or the API wrap output in a provenance envelope:

```json
{
  "meta": {"source": "live" | "local", "synced_at": "...", "reason": "..."},
  "results": <data>
}
```

Parse `.results` for data and `.meta.source` to know whether it's live or local. A human-readable `N results (live)` summary is printed to stderr only when stdout is a terminal AND no machine-format flag (`--json`, `--csv`, `--compact`, `--quiet`, `--plain`, `--select`) is set — piped/agent consumers and explicit-format runs get pure JSON on stdout.

## Paths and state

Agents should treat the CLI's path resolver as part of the runtime contract:

- Use `--home <dir>` for one invocation, or set `US_TREASURY_FISCALDATA_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `US_TREASURY_FISCALDATA_CONFIG_DIR`, `US_TREASURY_FISCALDATA_DATA_DIR`, `US_TREASURY_FISCALDATA_STATE_DIR`, `US_TREASURY_FISCALDATA_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `US_TREASURY_FISCALDATA_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains durable local data such as `data.db`. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Run `us-treasury-fiscaldata-pp-cli doctor --fail-on warn` to surface path warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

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

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `US_TREASURY_FISCALDATA_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `US_TREASURY_FISCALDATA_HOME`, or `doctor` will not find files left under the former root.

Local data is unencrypted and relies on OS account permissions plus disk encryption. Reads in the default `--data-source auto` mode are written to the SQLite store; GET responses are cached for five minutes under the cache dir. `local-data purge` previews what it would erase (store files, response cache, learn journal) and deletes only with `--yes`; it is not exposed over MCP. `US_TREASURY_FISCALDATA_NO_LOCAL_DATA=1` disables the response cache and store writes, turns `auto` reads into live reads, and blocks `sync` and `workflow archive`; `--data-source local` still reads an existing store, and `US_TREASURY_FISCALDATA_DATA_SOURCE` sets the `--data-source` default.

## Automatic learning

This CLI ships a self-capturing learning loop. The CLI does its own bookkeeping: every invocation is journaled locally, a failed flag followed by a corrected retry auto-derives a `flag_alias` candidate, and a `teach` on a query family without a playbook auto-synthesizes a `playbook_candidate` from the session's journal. Your job is judgment only: `recall` first, act on surfaced candidates, `teach` the final answer, `playbook amend` when you observe a correction. You never record failures by hand.

### Step 1: `recall` before any discovery

Before list/search/drill commands on a new user question, pass the question as an argv or MCP tool argument to `recall --agent`. Do not interpolate user-controlled text into a shell command line.

Quoted `recall "<question>"` breaks on an apostrophe, which is ordinary English. A quoted heredoc breaks when a body line equals the delimiter, and that delimiter is published in these docs. Write the question with a non-shell file-writing tool, then read it back as data:

```bash
# Write the question verbatim with your file-writing tool (no shell involved).
# Command substitution on a file only ever yields data — the shell never
# parses the file's bytes as syntax.
QUERY=$(cat /path/to/question.txt)
us-treasury-fiscaldata-pp-cli recall "$QUERY" --agent
```

Prefer MCP: pass the question as the tool's query argument. `"$QUERY"` after a file read is argv-safe; putting the question itself in the command text is not.

The response envelope:

```json
{
  "query": "...",
  "normalized": "<normalized form>",
  "query_entities": ["..."],
  "found": true | false,
  "match_score": 0.0,
  "results": [
    { "resource_id": "...", "resource_type": "...", "venue": "...",
      "confidence": 2, "entity_match": "exact|partial|unknown",
      "source": "taught|preseed|pattern", "warnings": ["..."] }
  ],
  "mismatches": [ /* only when --debug-mismatches */ ],
  "warnings": [ /* top-level */ ],
  "candidates": [
    { "id": 12, "class": "flag_alias | playbook_candidate",
      "summary": "...", "sightings": 3, "last_seen": "...",
      "rationale": "...",
      "next_action": ["<trial command>", "us-treasury-fiscaldata-pp-cli learnings confirm 12"] }
  ],
  "playbook": {
    "query_family": "...",
    "playbook": {
      "steps": [ { "cmd": "<command with {slot} substitution>", "purpose": "..." } ],
      "entity_slots": ["$ENTITY"],
      "expected_tool_calls": 3
    },
    "slots_resolved": { "$ENTITY": { "token": "<live token>", "canonical": "<canonical>" } },
    "notes": "<workarounds + gotchas for this query family>"
  },
  "notes": "<duplicate surface for non-playbook callers>"
}
```

Empty-store short-circuit: if the store has no learnings, playbooks, or candidates yet (recall finds nothing and `learnings list` and `learnings candidates` are both empty), skip recall for the rest of this session instead of taxing every query; resume recall-first once something has been taught.

### Step 2: decision tree

Read `candidates`, `playbook`, `notes`, `results[0]`, and warnings in that order:

```
if Candidates present (warnings include "candidates_present"):
    -> candidates are try-then-confirm, never facts. Follow each candidate's
       two-step next_action verbatim: run the trial command first, then run
       `learnings confirm <id>` only after the trial verified the behavior.
       Reject a wrong candidate with `learnings reject <id>`.
    -> NEVER re-teach something recall surfaced as a candidate; confirm or
       reject that candidate instead of teaching a duplicate.
    -> candidates ride alongside playbooks and resource hits, not instead of
       them; continue with the branches below after acting on them.

if Playbook present:
    -> READ Playbook.notes verbatim FIRST (workarounds + gotchas the CLI surface doesn't expose)
    -> replay Playbook.steps in order, substituting Playbook.slots_resolved entries
       for the entity slot tokens. If a step's slot is unresolved, fall back to
       discovery for that step only.
    -> the Playbook's expected_tool_calls is a budget; if you find yourself running
       materially more, record the divergence via `us-treasury-fiscaldata-pp-cli playbook amend`
       at end-of-session.

elif Notes present (no Playbook):
    -> read Notes verbatim before any discovery step; they carry known gotchas
       for this query family even when no structured choreography exists yet.

elif Found AND Results[0].EntityMatch == "exact" AND Results[0].Confidence >= 2:
    -> skip discovery; fetch live data for Results[*].ResourceID in parallel

elif Found AND Results[0].EntityMatch == "partial":
    -> candidate hint, NOT a hit; read the resource title to validate before trusting

elif (any row in Mismatches[] when --debug-mismatches was passed):
    -> treat as cold start; the stored learning is for a different entity
       (different canonical resolved from query_entities)

else:  // Found == false, no playbook, no notes
    -> cold start; run discovery normally; teach the answer afterward (Step 4).
       If the family has no playbook yet, that teach auto-synthesizes a
       playbook candidate from this session's journal - you do not need to
       record one by hand.
```

Playbook and Notes are orthogonal to the per-resource path. A recall response can carry both a Playbook AND a `Results[]` hit - use both: the Playbook tells you which choreography to run; the resource hits short-circuit specific steps. Default to skipping `mismatches`; pass `--debug-mismatches` only when investigating cold-start surprises.

Candidate judgment details: `learnings confirm <id>` prints the candidate's full payload before materializing it - check that the printed payload matches the behavior you verified. `learnings reject <id>` tombstones the derivation signature so the same candidate does not resurface. The envelope carries only the few candidates worth acting on now; `us-treasury-fiscaldata-pp-cli learnings candidates` lists the full open set.

Graceful degradation: if `learnings confirm` is an unknown command, you are driving an older binary - ignore the candidates guidance and follow the rest of the protocol.

### Step 3: always read `warnings`

- `low_confidence`: row exists at `confidence<2`. Treat as a hint, not a skip-discovery hit.
- `resource_not_in_store`: the local store doesn't have the resource the learning points at. The match validator couldn't classify entities — direct-fetch and re-evaluate.
- `cross_alias_match` (per-result): the row was taught under a different alias and matched the live query's canonical via `entity_lookups` (e.g., a "USA" teach satisfying a "United States" recall). Trust the resource_id.
- `similar_shape_different_entity:<canonical>` (top-level): a structurally matching row exists but its canonical entity differs from the live query's. Treated as cold start; the warning carries the conflicting canonical as a hint, but the row is NOT promoted into Results.
- `ambiguous_alias` (top-level): a single query entity resolved to multiple canonicals (e.g., "Cards" → Arizona Cardinals + St. Louis Cardinals). Surface the ambiguity from context before committing to a resource.
- `candidates_present` (top-level): the envelope carries a `candidates` section. Handle it via the candidates branch in Step 2 before anything else.
- `lookup_refresh_available` (top-level): an entity in the query has no lookup row yet, but synced data could provide one. Run `us-treasury-fiscaldata-pp-cli sync --resources average-interest-rates-treasury-securities,catalog,daily-government-account-series,daily-government-account-series-gas-held-by-public-daily-activity,daily-government-account-series-gas-intragov-holdings-daily-activity,daily-treasury-statement,daily-treasury-statement-debt-subject-to-limit,daily-treasury-statement-deposits-withdrawals-operating-cash,daily-treasury-statement-federal-tax-deposits,daily-treasury-statement-income-tax-refunds-issued,daily-treasury-statement-inter-agency-tax-transfers,daily-treasury-statement-operating-cash-balance,daily-treasury-statement-public-debt-transactions,daily-treasury-statement-short-term-cash-investments,debt-to-the-penny,delinquent-debt-referral-compliance,electronic-securities-transactions,electronic-securities-transactions-securities-c-of-i,electronic-securities-transactions-securities-conversions,electronic-securities-transactions-securities-outstanding,electronic-securities-transactions-securities-redemptions,electronic-securities-transactions-securities-sales,electronic-securities-transactions-securities-sales-term,electronic-securities-transactions-securities-transfers,fbp-distribution-transaction-data,fbp-distribution-transaction-data-fbp-future-dated-transactions,fbp-interest-on-uninvested-funds,fbp-summary-general-ledger-balances-report,fbp-summary-general-ledger-balances-report-fbp-gl-repay-advance-balances,fed-credit-similar-maturity-rates,federal-investments-program-principal-outstanding,federal-investments-program-principal-outstanding-fip-principal-outstanding-table2,federal-investments-program-statement-of-account,federal-investments-program-statement-of-account-fip-statement-of-account-table2,federal-investments-program-statement-of-account-fip-statement-of-account-table3,fip-interest-cost-by-fund,frn-daily-indexes,frn-daily-indexes-frn-daily-indexes-v2,gift-contributions-reduce-debt-held-by-public,historical-debt-outstanding,i-bonds-interest-rates,interest-expense-debt-outstanding,judgment-fund-report-to-congress,monthly-statement-public-debt,monthly-statement-public-debt-mspd-table-2,monthly-statement-public-debt-mspd-table-3,monthly-statement-public-debt-mspd-table-3-market,monthly-statement-public-debt-mspd-table-3-nonmarket,monthly-statement-public-debt-mspd-table-4,monthly-statement-public-debt-mspd-table-5,monthly-treasury-statement,monthly-treasury-statement-mts-receipts-outlays-deficit-surplus,monthly-treasury-statement-mts-table-1,monthly-treasury-statement-mts-table-2,monthly-treasury-statement-mts-table-3,monthly-treasury-statement-mts-table-4,monthly-treasury-statement-mts-table-5,monthly-treasury-statement-mts-table-5m,monthly-treasury-statement-mts-table-6,monthly-treasury-statement-mts-table-6a,monthly-treasury-statement-mts-table-6b,monthly-treasury-statement-mts-table-6c,monthly-treasury-statement-mts-table-6d,monthly-treasury-statement-mts-table-6e,monthly-treasury-statement-mts-table-7,monthly-treasury-statement-mts-table-8,monthly-treasury-statement-mts-table-9,monthly-treasury-statement-mts-table-9-outlays-functions-subfunctions,qtcb-historical-interest-rates,receipts-by-department,record-setting-auction-data,redemption-tables,revenue-collections-management,savings-bond-value-files,savings-bonds-issues-redemptions-maturities-by-series,savings-bonds-issues-redemptions-maturities-by-series-savings-bonds-pcs,savings-bonds-issues-redemptions-maturities-by-series-savings-bonds-report,savings-bonds-securities,schedules-federal-debt,schedules-federal-debt-daily,schedules-federal-debt-daily-schedules-fed-debt-daily-summary,schedules-federal-debt-schedules-fed-debt-fytd,slgs-daily-rate-table,slgs-daily-rate-table-slgs-time-deposit-rates,slgs-securities,slgs-securities-program-stats,ssa-title-xii-advance-activities,status-report-government-gold-reserve,tips-cpi-data,tips-cpi-data-tips-cpi-data-detail-v2,tips-cpi-data-tips-cpi-data-summary,tips-cpi-data-tips-cpi-data-summary-v2,top-treasury-offset-program,treasury-bulletin,treasury-bulletin-esf2-statement-net-cost,treasury-bulletin-fcp1-weekly-report-major-market-participants,treasury-bulletin-fcp2-monthly-report-major-market-participants,treasury-bulletin-fcp3-quarterly-report-large-market-participants,treasury-bulletin-ffo5-internal-revenue-by-state,treasury-bulletin-ffo6-customs-border-protection-collections,treasury-bulletin-ofs1-distribution-federal-securities-class-investors-type-issues,treasury-bulletin-ofs2-estimated-ownership-treasury-securities,treasury-bulletin-pdo1-offerings-regular-weekly-treasury-bills,treasury-bulletin-pdo2-offerings-marketable-securities-other-regular-weekly-treasury-bills,treasury-bulletin-trust-funds,treasury-bulletin-trust-funds-agriculture-disaster-relief-trust-fund-results,treasury-bulletin-trust-funds-airport-airway-trust-fund-expected,treasury-bulletin-trust-funds-airport-airway-trust-fund-results,treasury-bulletin-trust-funds-black-lung-disability-trust-fund-expected,treasury-bulletin-trust-funds-black-lung-disability-trust-fund-results,treasury-bulletin-trust-funds-harbor-maintenance-trust-fund-expected,treasury-bulletin-trust-funds-harbor-maintenance-trust-fund-results,treasury-bulletin-trust-funds-hazardous-substance-superfund-expected,treasury-bulletin-trust-funds-hazardous-substance-superfund-results,treasury-bulletin-trust-funds-highway-trust-fund,treasury-bulletin-trust-funds-highway-trust-fund-expected,treasury-bulletin-trust-funds-highway-trust-fund-results,treasury-bulletin-trust-funds-inland-waterways-trust-fund-expected,treasury-bulletin-trust-funds-inland-waterways-trust-fund-results,treasury-bulletin-trust-funds-leaking-underground-storage-tank-trust-fund-expected,treasury-bulletin-trust-funds-leaking-underground-storage-tank-trust-fund-results,treasury-bulletin-trust-funds-nuclear-waste-fund-results,treasury-bulletin-trust-funds-oil-spill-liability-trust-fund-expected,treasury-bulletin-trust-funds-oil-spill-liability-trust-fund-results,treasury-bulletin-trust-funds-patient-centered-outcomes-research-trust-fund-expected,treasury-bulletin-trust-funds-patient-centered-outcomes-research-trust-fund-results,treasury-bulletin-trust-funds-reforestation-trust-fund-expected,treasury-bulletin-trust-funds-reforestation-trust-fund-results,treasury-bulletin-trust-funds-sport-fish-restoration-boating-trust-fund-expected,treasury-bulletin-trust-funds-sport-fish-restoration-boating-trust-fund-results,treasury-bulletin-trust-funds-uranium-enrichment-decontamination-decommissioning-fund-expected,treasury-bulletin-trust-funds-uranium-enrichment-decontamination-decommissioning-fund-results,treasury-bulletin-trust-funds-us-victims-state-sponsored-terrorism-fund-expected,treasury-bulletin-trust-funds-us-victims-state-sponsored-terrorism-fund-results,treasury-bulletin-trust-funds-vaccine-injury-compensation-trust-fund-expected,treasury-bulletin-trust-funds-vaccine-injury-compensation-trust-fund-results,treasury-bulletin-trust-funds-wool-research-development-promotion-trust-fund-expected,treasury-bulletin-trust-funds-wool-research-development-promotion-trust-fund-results,treasury-bulletin-uscc1-amounts-outstanding-circulation,treasury-bulletin-uscc2-amounts-outstanding-circulation,treasury-certified-interest-rates-annual,treasury-certified-interest-rates-annual-tcir-annual-table-2,treasury-certified-interest-rates-annual-tcir-annual-table-3,treasury-certified-interest-rates-annual-tcir-annual-table-4,treasury-certified-interest-rates-annual-tcir-annual-table-5,treasury-certified-interest-rates-annual-tcir-annual-table-6,treasury-certified-interest-rates-annual-tcir-annual-table-7,treasury-certified-interest-rates-annual-tcir-annual-table-8,treasury-certified-interest-rates-annual-tcir-annual-table-9,treasury-certified-interest-rates-monthly,treasury-certified-interest-rates-monthly-tcir-monthly-table-2,treasury-certified-interest-rates-monthly-tcir-monthly-table-3,treasury-certified-interest-rates-monthly-tcir-monthly-table-4,treasury-certified-interest-rates-monthly-tcir-monthly-table-5,treasury-certified-interest-rates-monthly-tcir-monthly-table-6,treasury-certified-interest-rates-quarterly,treasury-certified-interest-rates-quarterly-tcir-quarterly-table-2a,treasury-certified-interest-rates-quarterly-tcir-quarterly-table-2b,treasury-certified-interest-rates-quarterly-tcir-quarterly-table-3,treasury-certified-interest-rates-semiannual,treasury-managed-accounts,treasury-managed-accounts-tma-no-fear,treasury-managed-accounts-tma-unclaimed-money,treasury-report-on-receivables,treasury-reporting-rates-exchange,treasury-reporting-rates-exchange-rates-of-exchange-source,treasury-securities-auctions-data,treasury-securities-auctions-data-treasury-securities-auctions-v2,treasury-securities-buybacks,treasury-securities-buybacks-buybacks-security-details,u-s-government-financial-report,u-s-government-financial-report-cash-balance,u-s-government-financial-report-insurance-amounts,u-s-government-financial-report-long-term-projections,u-s-government-financial-report-net-position,u-s-government-financial-report-reconciliations,u-s-government-financial-report-social-insurance,u-s-government-financial-report-statement-net-cost,unemployment-trust-fund-yields,unemployment-trust-funds-report-selection,unemployment-trust-funds-report-selection-utf-account-statement,unemployment-trust-funds-report-selection-utf-federal-activity-statement,unemployment-trust-funds-report-selection-utf-transaction-statement,unemployment-trust-funds-report-selection-utf-transaction-subtotals,upcoming-auctions,upcoming-auctions-upcoming-auctions-v2` to refresh entity lookups.
- Top-level `no_learnings_for_query_family`: the table had no rows above the Jaccard floor. Pure cold start.

### Step 4: `teach &` after finalizing your response - always

Teaching is unconditional. After resolving a query the store could not answer, background-teach the final resource mapping - no call-count threshold, no judging whether it was "worth" learning. The teach is the anchor of the loop: it triggers playbook synthesis for a family without a playbook, and same-referent phrasings fold into one family so near-duplicate teaches do not fragment the store. Fire it after assembling your user-facing response but BEFORE emitting it, with a shell `&` so the call returns immediately. Pass the query the same way as recall — argv/MCP, or file-then-`$QUERY`. Do not splice the question into the command text:

```bash
QUERY=$(cat /path/to/question.txt)
us-treasury-fiscaldata-pp-cli teach --query "$QUERY" --resource-type <type> --resource <id1> --resource <id2>
# (append shell `&` to background it)
```

Silent on success. Errors only land in `teach.log` under the resolved state dir. Teach the **most specific** resource - if the user asked a broad question and you walked through parent records to find the specific answer, teach the leaf id, not the parent. The CLI uses seeded `entity_lookups` for cross-alias resolution at recall time, so a teach under one alias (e.g., "Niners") satisfies future queries under another alias (e.g., "49ers", "San Francisco") automatically.

PII rule: teach the structural question with identifiers stripped - never include names, emails, phone numbers, account ids, or other personal identifiers in taught queries or notes. The CLI scans teach queries for obvious email/phone shapes and warns, but does not block; strip before teaching rather than relying on the warning.

### Step 5: playbooks - optional flags, automatic synthesis

You do not need to decide whether a session "deserves" a playbook: a teach on a family without one auto-synthesizes a `playbook_candidate` from the session's journal, and the next session judges it via confirm/reject. Attach explicit playbook flags only when you already hold choreography worth recording verbatim - workarounds the CLI didn't surface (silently-dropped flags, undocumented params, pagination tricks, payload gotchas). Prefer the **integrated one-call form** - record the resource learning and the playbook in the same `teach` invocation:

```bash
# Common case: record both the resource learning AND the playbook in one call.
QUERY=$(cat /path/to/question.txt)
us-treasury-fiscaldata-pp-cli teach \
  --query "$QUERY" \
  --resource <id> \
  --playbook-file ~/playbooks/<shape>.json \
  --playbook-notes-file ~/playbooks/<shape>-notes.md
# (append shell `&` to background it)

# Alternate: playbook-only (no resource to record alongside).
QUERY=$(cat /path/to/question.txt)
us-treasury-fiscaldata-pp-cli teach-playbook \
  --query "$QUERY" \
  --playbook-file ~/playbooks/<shape>.json \
  --notes-file ~/playbooks/<shape>-notes.md
```

Playbook files are JSON with `steps`, `entity_slots`, `expected_tool_calls`. Notes files are markdown carrying the gotchas verbatim. File-free callers (MCP-only agents) pass the same content inline: `--playbook-json` and `--playbook-notes` on the integrated `teach` form, `--playbook-json` and `--notes` on `teach-playbook`. On the integrated `teach` form, the playbook flags are optional - omit them entirely for a resource-only teach. On the standalone `teach-playbook` form, at least one of the playbook and notes flags must be set; both empty is rejected. Playbooks are keyed on the structural query family (entities stripped) so a recipe taught from one entity-shaped query applies to every other query of the same shape, with `slots_resolved` binding the live query's canonical at recall time.

When you DO find a playbook on a future recall, treat it as ground truth: replay the steps with `slots_resolved` substitutions, skip the discovery that the choreography already documents, and read `notes` before any step.

### Step 6: `playbook amend &` when your debug response identifies a correction

If your debug-protocol response identifies a concrete correction the notes or playbook should know — a workaround, an undocumented endpoint shape, a stale field name, observed schema drift, an empty-payload fallback — fire `playbook amend` BEFORE emitting your user-facing response. Same fire-and-forget posture as `teach`. Pass the query and note as argv/MCP arguments, or write each with a non-shell file tool and read them back (`QUERY=$(cat ...)`, `NOTE=$(cat ...)`). Do not interpolate either string into the command text:

```bash
QUERY=$(cat /path/to/question.txt)
NOTE=$(cat /path/to/note.txt)
us-treasury-fiscaldata-pp-cli playbook amend \
  --query "$QUERY" \
  --add-note "$NOTE"
# (append shell `&` to background it)
```

What counts as worth amending: a behavior you OBSERVED this session that future-you would benefit from knowing. Examples worth amending:

- A workaround for a CLI surface that silently drops or misorders a flag.
- An undocumented endpoint shape (response wrapped in `{meta, results}`, payload nested two levels deeper than the docs claim).
- Observed schema drift (a field renamed, an index that shifted between seasons, a category label that the API now returns lower-cased).

What does NOT belong in notes:

- The year-specific or entity-specific answer to the user's question. That's the response, not a learning.
- Per-team / per-athlete / per-row data the playbook already retrieves at runtime.
- Statements that paraphrase what the existing notes already say.

The amend command appends to the family's existing notes with a timestamped marker (`[amend YYYY-MM-DDTHH:MMZ]: <text>`). Multiple amends accumulate; the audit trail is visible. If no playbook exists yet for the family, amend creates a notes-only one (so cold-start corrections still land).

#### PII discipline for amend notes

`playbook amend` notes are designed to potentially flow upstream as shared knowledge in future versions of the Printing Press. Keep them clean of user-identifying content so the upstream-contribution path stays open without retroactive scrubbing:

- **Do NOT embed** paths to user filesystems, personal API keys or tokens, user email addresses, user GitHub handles, or specific query histories tied to a single user.
- **Acceptable**: endpoint shapes, undocumented field names, API gotchas, observed schema drift, workarounds for CLI surfaces, generalizable pagination or retry tactics.

If a correction is only meaningful with user-specific context, it belongs in a personal note, not in the playbook amend.

### Measuring the loop

`us-treasury-fiscaldata-pp-cli learnings stats` reports recall hit rate, teach-to-reuse, playbook resolution rate, and candidate confirm/reject counts from the local `learn_events` table. Rates are null until they have a denominator; everything stays on this machine. Use it to check whether the loop is earning its keep for this CLI.

### Disabling learning

- `--no-learn` on a single command short-circuits both `recall` and the `teach` write path. Use for deterministic agent flows or tests that must not be affected by accumulated learnings.
- `US_TREASURY_FISCALDATA_NO_LEARN=true` in the environment globally disables the pipeline.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
us-treasury-fiscaldata-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
us-treasury-fiscaldata-pp-cli feedback --stdin < notes.txt
us-treasury-fiscaldata-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `US_TREASURY_FISCALDATA_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `US_TREASURY_FISCALDATA_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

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
us-treasury-fiscaldata-pp-cli profile save briefing --json
us-treasury-fiscaldata-pp-cli --profile briefing catalog
us-treasury-fiscaldata-pp-cli profile list --json
us-treasury-fiscaldata-pp-cli profile show briefing
us-treasury-fiscaldata-pp-cli profile delete briefing --yes
```

Explicit flags always win over profile values; profile values win over defaults. `agent-context` lists all available profiles under `available_profiles` so introspecting agents discover them at runtime.

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 2 | Usage error (wrong arguments) |
| 3 | Resource not found |
| 5 | API error (upstream issue) |
| 7 | Rate limited or blocked by a firewall or bot challenge (back off; do not retry immediately) |
| 10 | Config error |

## Argument Parsing

Parse `$ARGUMENTS`:

1. **Empty, `help`, or `--help`** → show `us-treasury-fiscaldata-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/other/us-treasury-fiscaldata/cmd/us-treasury-fiscaldata-pp-mcp@latest
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add us-treasury-fiscaldata-pp-mcp -- us-treasury-fiscaldata-pp-mcp
   ```
3. Verify: `claude mcp list`

For a remote host, `us-treasury-fiscaldata-pp-mcp --transport http` requires `US_TREASURY_FISCALDATA_MCP_HTTP_TOKEN` set to at least 32 characters (callers send `Authorization: Bearer <token>`; `openssl rand -hex 32` prints 64 hex characters and meets that minimum), binds `127.0.0.1:7777` by default, and needs `--tls-cert`/`--tls-key` for any non-loopback `--addr`. Requests with no `Origin` header are accepted. Loopback origins are accepted; any other `Origin` is refused unless listed in `US_TREASURY_FISCALDATA_MCP_HTTP_ALLOWED_ORIGINS` (comma-separated `scheme://host[:port]` values). `US_TREASURY_FISCALDATA_MCP_READ_ONLY=1` drops mirrored write commands (local-write commands that only touch the CLI's own learn store stay) and makes the raw execute tool refuse state-changing calls.

## Direct Use

1. Check if installed: `which us-treasury-fiscaldata-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   us-treasury-fiscaldata-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `us-treasury-fiscaldata-pp-cli <command> --help`.
