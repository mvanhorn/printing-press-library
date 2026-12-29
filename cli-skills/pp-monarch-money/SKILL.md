---
name: pp-monarch-money
description: "Use Monarch Money CLI for personal finance account balances, tags, categories, transactions, cashflow summaries, explicit transaction CRUD and split workflows, and guarded read-only GraphQL queries. Use when the user asks about Monarch Money data, recent spending, tagged transactions, account balances, cashflow, or transaction cleanup from a terminal or agent workflow."
author: "Count"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - monarch-money-pp-cli
    install:
      - kind: go
        bins: [monarch-money-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/payments/monarch-money/cmd/monarch-money-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/payments/monarch-money/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# Monarch Money — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `monarch-money-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install monarch-money --cli-only
   ```
2. Verify: `monarch-money-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.6 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/payments/monarch-money/cmd/monarch-money-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

## When to Use This CLI

Use this CLI when the user asks about:

- Monarch Money account balances
- Monarch Money transaction tags
- recent or date-filtered Monarch transactions
- monthly or custom-period cashflow
- creating, updating, tagging, or deleting a specific Monarch transaction
- listing savings goals, creating a goal, or allocating existing funds to one
- a specific read-only Monarch GraphQL query

Do not use it for rule changes, account refreshes, or broad remote writes. Transaction, category, budget, and savings goal writes are available only through explicit first-class commands that dry-run by default and require `--yes` to apply.

## Authentication

The CLI supports a saved session or an environment token. Prefer environment variables over putting secrets directly in shell history:

```bash
MONARCH_EMAIL='user@example.com' MONARCH_PASSWORD='...' monarch-money-pp-cli login
```

If MFA is required:

```bash
MONARCH_EMAIL='user@example.com' MONARCH_PASSWORD='...' monarch-money-pp-cli login --mfa 123456
```

Alternatively, set an existing token:

```bash
export MONARCH_TOKEN='...'
```

Then verify:

```bash
monarch-money-pp-cli doctor
```

## Unique Capabilities

These capabilities aren't available in generic shell access to Monarch data.

- **`query`** — Run custom read-only GraphQL query files while refusing files that contain GraphQL mutations.

  _Use when the built-in account, tag, transaction, and cashflow commands are too narrow but the workflow still needs a read-only guard._

```bash
monarch-money-pp-cli query query.graphql --operation OperationName --variables '{"limit":10}'
```

- **Transaction CRUD commands** — Create, update, tag, and delete individual transactions through narrow mutation commands.

  _Use these for transaction cleanup after the user has identified the intended transaction. Omit `--yes` first to inspect the dry-run payload._

```bash
monarch-money-pp-cli transactions update TRANSACTION_ID --notes 'Reviewed'
monarch-money-pp-cli transactions update TRANSACTION_ID --notes 'Reviewed' --yes
```

## Best command mapping

- "Are we connected to Monarch?" → `monarch-money-pp-cli status`
- "Show account balances" → `monarch-money-pp-cli accounts`
- "What tags exist?" → `monarch-money-pp-cli tags --limit 200`
- "Recent transactions" → `monarch-money-pp-cli transactions --days 30 --limit 50`
- "Cashflow this month" → `monarch-money-pp-cli cashflow`
- "Cashflow in January" → `monarch-money-pp-cli cashflow --start 2026-01-01 --end 2026-01-31`
- "Update this transaction note" → `monarch-money-pp-cli transactions update TRANSACTION_ID --notes 'NOTE'`, then rerun with `--yes` after review
- "What category IDs exist?" → `monarch-money-pp-cli categories`
- "Show this transaction in full" → `monarch-money-pp-cli transactions get TRANSACTION_ID`
- "Pay for this from a savings goal" → `monarch-money-pp-cli goals`, then `monarch-money-pp-cli transactions link-goal TRANSACTION_ID --goal-id GOAL_ID`, then rerun with `--yes` after review
- "Split this transaction" → `monarch-money-pp-cli transactions split TRANSACTION_ID --file splits.json --expect-total AMOUNT`, then rerun with `--yes` after review
- "Put these tags on this transaction" → `monarch-money-pp-cli transactions set-tags TRANSACTION_ID --tag-id TAG_ID`, then rerun with `--yes` after review
- "Set this category's budget for a month" → `monarch-money-pp-cli budget set CATEGORY_ID --month YYYY-MM --amount AMOUNT`, then rerun with `--yes` after review
- "Rename this category" → `monarch-money-pp-cli categories rename CATEGORY_ID --name 'NAME'`, then rerun with `--yes` after review
- "Turn on rollover for this category" → `monarch-money-pp-cli categories rollover CATEGORY_ID --start YYYY-MM`, then rerun with `--yes` after review
- "Make a new category" → `monarch-money-pp-cli categories create --group-id GROUP_ID --name NAME`, then rerun with `--yes` after review
- "Need raw output for analysis" → add `--json`

## Command reference

**accounts** — List financial accounts with balances, account type, and institution.

- `monarch-money-pp-cli accounts` — List account balances in a table.
- `monarch-money-pp-cli accounts --limit 10` — Display the first 10 accounts.
- `monarch-money-pp-cli accounts --json` — Return the raw GraphQL account payload.

**tags** — List household transaction tags and transaction counts.

- `monarch-money-pp-cli tags` — List tags and transaction counts.
- `monarch-money-pp-cli tags --search travel --limit 20` — Search tags by name.

**tags create** — Preview a household tag. Creating a tag leaves transactions unchanged.

- `monarch-money-pp-cli tags create --name "Travel"` — Check for an existing name ignoring case and preview the new tag. The default color is blue (`#1348A5`). Use `--color "#19D2A5"` to choose another color.
- After approval, repeat with `--yes`. The command reads back the saved tag and verifies its ID, name and color. If verification fails, list tags before retrying.

**transactions** — List recent transactions with date, merchant, category, account, amount, and tags.

- `monarch-money-pp-cli transactions` — List recent transactions using the default 30-day window.
- `monarch-money-pp-cli transactions --days 7 --limit 25` — List recent transactions for a shorter window.
- `monarch-money-pp-cli transactions --start 2026-01-01 --end 2026-01-31 --json` — Return a custom date range as JSON.
- `monarch-money-pp-cli transactions --tag-id TAG_ID` — Filter by Monarch tag ID.

**categories** — List transaction categories with group and ID.

- `monarch-money-pp-cli categories` — List enabled categories by group.
- `monarch-money-pp-cli categories --json` — Return the raw payload, including disabled categories.

**categories create** — Create a category. Dry-runs unless `--yes` is passed.

- `monarch-money-pp-cli categories create --group-id GROUP_ID --name 'Payment Plans' --icon '🧾' --rollover-start 2026-10` — Preview a category with monthly rollover from October; `--rollover-balance` sets a starting balance.
- With `--yes`, refuses if an enabled category already has that name or the group ID is unknown, then reads the new category back.

**categories rollover** — Turn monthly rollover on or off for an existing category. Dry-runs unless `--yes` is passed.

- `monarch-money-pp-cli categories rollover CATEGORY_ID --start 2026-08 --starting-balance 0` — Preview turning rollover on from August.
- `monarch-money-pp-cli categories rollover CATEGORY_ID --off` — Preview turning it off.

**categories rename** — Rename an existing category, refusing a name another category already uses. Dry-runs unless `--yes` is passed.

- `monarch-money-pp-cli categories rename CATEGORY_ID --name 'New Name'` — Preview the rename.
- With `--yes`, resends the category's current name, icon, and group with the change, refuses system categories, and prints `before` and `after`.

**budget set** — Set one category's planned amount for one month. Dry-runs unless `--yes` is passed.

- `monarch-money-pp-cli budget set CATEGORY_ID --month 2026-12 --amount 29` — Preview a December budget of $29.
- Add `--apply-to-future` to also use the amount for later months. With `--yes`, refuses a category with no budget row, then reads the month back and prints `before` and `after`.

**goals** — List savings goals with ID, name, current balance, and target.

- `monarch-money-pp-cli goals create --name "Trip" --type vacation --target 1000` previews a goal with no planned monthly contribution. Existing names are checked case-insensitively.
- `monarch-money-pp-cli goals contribute GOAL_ID --account-id ACCOUNT_ID --amount 25 --expect-balance 0` previews an allocation to an active or archived goal. Use `--expect-balance=-5` for a deficit. Check the goal, source account, available cash, and other earmarks. This changes tracking only and never moves bank funds.
- Both commands read live data. Use positive targets and contributions with at most two decimal places. Apply with `--yes` only after review. If read-back fails, inspect Monarch before retrying.

**transactions link-goal** — Link a transaction to a savings goal so the goal covers it; `--unlink` removes the link. Dry-runs unless `--yes` is passed; with `--yes`, reads the transaction back and checks `savingsGoalEvent`. Do not use `transactions update --goal-id`; that sets a legacy field the app ignores.

**transactions get** — Show one transaction as JSON, including splits, tags, notes, goal, and attachment metadata.

- `monarch-money-pp-cli transactions get TRANSACTION_ID` — Capture a before snapshot.

**transactions split** — Split a transaction into category lines, or remove its splits. Dry-runs offline unless `--yes` is passed.

- `monarch-money-pp-cli transactions split TRANSACTION_ID --file splits.json --expect-total -142.37` — Preview a split. The file is `[{"merchantName": "...", "amount": -82.17, "categoryId": "..."}, ...]`; amounts use the parent's sign and must sum to `--expect-total` exactly.
- `monarch-money-pp-cli transactions split TRANSACTION_ID --clear --expect-total -142.37` — Preview removing all splits.
- With `--yes`, the command re-reads the transaction and refuses if Monarch returns a different transaction (a pending charge that posted), the amount differs, the target is itself a split line, or it already has splits (pass `--replace` to overwrite). Output includes `before` and `after` so the change can be reversed.

**transactions create** — Create a manual transaction. Dry-runs unless `--yes` is passed.

- `monarch-money-pp-cli transactions create --date 2026-01-15 --account-id ACCOUNT_ID --amount -42.50 --merchant 'Coffee Shop' --category-id CATEGORY_ID` — Preview a create mutation.
- Add `--yes` to apply after reviewing the dry-run payload.

**transactions update** — Update a transaction by ID. Dry-runs unless `--yes` is passed.

- `monarch-money-pp-cli transactions update TRANSACTION_ID --category-id CATEGORY_ID --notes 'Reviewed'` — Preview a transaction update.
- Supported update flags include `--category-id`, `--merchant`, `--goal-id`, `--amount`, `--date`, `--hide-from-reports true|false`, `--needs-review true|false`, and `--notes`.

**transactions set-tags** — Replace all tags on a transaction. Dry-runs unless `--yes` is passed.

- `monarch-money-pp-cli transactions set-tags TRANSACTION_ID --tag-id TAG_ID --tag-id ANOTHER_TAG_ID` — Preview replacing tags.
- `monarch-money-pp-cli transactions set-tags TRANSACTION_ID --clear` — Preview clearing tags.

**transactions delete** — Delete a transaction by ID. Dry-runs unless `--yes` is passed.

- `monarch-money-pp-cli transactions delete TRANSACTION_ID` — Preview deleting a transaction.

**cashflow** — Summarize income, expenses, net savings, and savings rate for a date range.

- `monarch-money-pp-cli cashflow` — Summarize the current month.
- `monarch-money-pp-cli cashflow --start 2026-01-01 --end 2026-01-31` — Summarize a custom period.

**query** — Run a read-only GraphQL query from a file for advanced/debug workflows.

- `monarch-money-pp-cli query query.graphql --operation OperationName --variables '{"limit":10}'` — Run a read-only query file.

**doctor** — Check local configuration and Monarch connectivity.

- `monarch-money-pp-cli doctor` — Validate auth and connectivity.

**status** — Verify the current Monarch Money session by making a read-only GraphQL request.

- `monarch-money-pp-cli status` — Confirm the current session can reach Monarch.

## Safety notes

Transaction write commands dry-run by default and require `--yes` before sending a mutation to Monarch. Use transaction IDs for writes; do not guess ambiguous targets from merchant names or amounts.

The advanced `query` command refuses GraphQL files containing `mutation`; do not use it as a write escape hatch.

Do not print or expose `MONARCH_TOKEN`, saved session contents, email/password values, or raw authentication responses.
