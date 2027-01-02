# Polish: nhl-pp-cli

Ship recommendation: ship. Further polish recommended: no.

| Metric | Before | After |
|---|---|---|
| Scorecard | 89/100 | 91/100 |
| Verify | 100% (74/74) | 100% |
| Live check | 5/6 (one environmental timeout) | 6/6 |
| Tools audit | 9 pending | 0 |
| gosec, hand-written code | 0 | 0 |
| go vet | 0 | 0 |

Fixes applied:
- mcp-descriptions.json overrides for 9 thin MCP tool descriptions, checked against live responses; stats_franchises no longer claims fields the API does not return
- Help text for h2h, players compare, players form, schedule density, standings race and the team parent leads with a verb and names key inputs
- players form and players compare print a stderr note listing other active matches when a surname is ambiguous (TestOtherActiveMatches)

Skipped (generator-owned or structural): dead retainCLIQueryParams in helpers.go; 48 gosec findings in generated files; MCP remote transport and tool design (need a spec mcp block); cache freshness score; cosmetic output nits.

Post-polish live dogfood full: PASS, 278/278, novel features 6/6. phase5-acceptance.json status pass.
