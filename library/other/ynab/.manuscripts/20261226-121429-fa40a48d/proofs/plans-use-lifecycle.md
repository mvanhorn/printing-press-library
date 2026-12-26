# plans use: real run proof (local write only)

Commands:
1. `ynab-pp-cli plans use last-used --json` : exit 0

Verification: `default-plan.json` existed under the sandbox user config directory afterward.

Sandbox: a disposable HOME and XDG directory set. The command reads the API and writes only the local setting; nothing was written to YNAB.
Cleanup: the sandbox and all captured output were deleted. Succeeded.
