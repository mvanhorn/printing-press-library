# accounts reconcile: real run proof (read-only)

Commands:
1. `ynab-pp-cli accounts get last-used --json` (used only to pick one open account id at runtime; output not saved)
2. `ynab-pp-cli accounts reconcile <account-id> --statement-balance 0.00 --json` : exit 0

Result: the response had account_id, statement_balance, local_cleared_total, difference, note and candidate_transactions fields. No values were recorded.

Sandbox: a disposable HOME and XDG directory set. Reads only against the live API; nothing was written to YNAB.
Cleanup: the sandbox and all captured output were deleted. Succeeded.
