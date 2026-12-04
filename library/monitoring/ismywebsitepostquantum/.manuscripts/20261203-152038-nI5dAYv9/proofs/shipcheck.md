# Shipcheck

All seven validation legs passed in the final run. Runtime verification passed 23 of 23 mock checks. The final Printing Press scorecard was 80/100, grade A. The independent output reviewer cleared the comparison sample.

The code review verified blank input rejection, full report validation, bounded local file reads, and command registration across regenerations. Gosec loaded all packages and reported zero findings in the changed command files. Scaffold-wide diagnostics remain in runstate. The MCP tool and PII audits reported zero findings.

The live matrix confirmed the hosted-contract command and offline comparison. Its generic runner excluded the check dry-run case because this generated preview uses a provenance-wrapped result. The preview and its blank-domain failure were also checked directly. See the live validation manuscript for the local upstream and hosted proofs.
