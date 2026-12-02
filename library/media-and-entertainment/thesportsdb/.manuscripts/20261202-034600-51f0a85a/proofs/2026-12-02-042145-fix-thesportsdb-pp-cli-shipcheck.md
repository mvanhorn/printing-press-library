# Shipcheck: thesportsdb-pp-cli

## Run 1
- Legs: 5/7 PASS. validate-narrative and verify-skill FAIL. Scorecard 92/100 (A).
- Blockers: recipe `leagues next 4328` used a positional, but the command takes `--id`; `settle --league` failed only because the staged binary was older than the sources (rebuilt by scorecard later in the same run).

## Fixes
- research.json, README.md, SKILL.md: `leagues next --id 4328`.

## Run 2
- Legs: 7/7 PASS. verify PASS, dogfood PASS, verify-skill PASS, validate-narrative PASS. Scorecard 92/100 (A).
- Live sample: 5/6. The miss was tv-next getting a real HTTP 429 from TheSportsDB after shipcheck's own calls used the free 30/min budget; the command reported the rate limit as an error (not empty output), which is the intended behavior.
- Dead code 3/5: endpointPositionalArgs and retainCLIQueryParams are generator helpers, not hand code.

## Verdict
ship
