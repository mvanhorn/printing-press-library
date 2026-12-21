# flow-pp-cli shipcheck

## Loop 1 (shipcheck-1.log): FAIL 2/7
- validate-narrative: `media download --all` unknown flag — stale staged binary (build/stage/bin older than sources when the leg ran).
- verify-skill: 6x positional-args — `queue estimate` / `queue collect` Use strings lacked `[file]` though RunE accepts a file positional.
- verify PASS 48/48, scorecard 96/100 A.

## Fixes
- Use: "estimate [file]", "collect [file]".
- Rebuilt build/stage/bin/flow-pp-cli.

## Loop 2 (shipcheck-2.log): PASS 7/7
- verify PASS 100% (50/50, 0 critical); validate-narrative PASS; dogfood PASS (novel 7/7; WARN only generated dead helper retainCLIQueryParams); workflow-verify PASS; apify-audit PASS; verify-skill PASS; scorecard 96/100 Grade A.
- Sample output probe (live, read-only, isolated home with imported cookies): 6/6 pass, 1 skipped.
- Scorecard gaps: MCP Remote Transport 5/10 (stdio only by choice: no hosted HTTP exposure of a cookie-authenticated account), MCP Tool Design 7/10.

## Behavioral notes
- Live-verified reads: credits, projects, media list, sessions, models, entitlements, tools, styles, credits runway, queue estimate, sync (+media fan-out), media download error path.
- Not live-verifiable on this account (one empty project): media download success path, watch transitions, queue collect matching, reconcile verdicts, spend totals; covered by fake-server unit tests with content assertions.

## Verdict: ship
