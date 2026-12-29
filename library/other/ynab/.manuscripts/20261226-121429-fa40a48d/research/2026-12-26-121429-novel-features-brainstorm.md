# Novel features brainstorm (ynab reprint, 2026-12-26)

Saved from the novel-features subagent. Personas: (1) agent over MCP, (2) weekly budget reviewer with several plans, (3) statement reconciler, (4) net-worth projector.

## Candidates (pre-cut)
1 categories spending (keep); 2 export balances (prior-keep); 3 accounts reconcile (prior-keep); 4 payees profile (prior-keep); 5 plans use default plan (keep); 6 transactions triage (keep); 7 payees spending (fold into 1 as --group-by payee); 8 months health; 9 transactions duplicates; 10 payees unused; 11 scheduled detect; 12 categories compare (fold into 1 --by month); 13 cashflow; 14 networth history (prior cut); 15 categories forecast (prior cut); 16 categories suggest-funding (prior cut); 17 scheduled forecast (prior cut).

## Survivors
| # | Feature | Command | Score | Buildability | data-source |
|---|---------|---------|-------|--------------|-------------|
| 1 | Category spending report | categories spending | 10/10 | hand-code | local |
| 2 | Export balances | export balances | 9/10 | hand-code | live |
| 3 | Accounts reconcile | accounts reconcile | 9/10 | hand-code | live |
| 4 | Payee profile | payees profile | 7/10 | hand-code | live |
| 5 | Default plan setting | plans use | 9/10 | hand-code | live |
| 6 | Transaction triage queue | transactions triage | 8/10 | hand-code | local |

## Killed
payees spending (same as 1), months health (competitors cover, no local leverage), transactions duplicates (not weekly, unverifiable), payees unused (monthly, delete-driving), scheduled detect (heuristic, competitor ships it), categories compare (folded into 1), cashflow (YNAB app covers), networth history / categories forecast / categories suggest-funding / scheduled forecast (previously cut by the maintainer).

## Reprint verdicts
export balances: keep. accounts reconcile: keep (full history since 2000-01-01, live read). payees profile: keep (live read).
