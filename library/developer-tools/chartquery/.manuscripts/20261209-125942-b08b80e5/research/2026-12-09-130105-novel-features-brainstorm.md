# Novel-features brainstorm (subagent output, 2026-12-09)

## Customer model
- Maya, backend engineer, weekly KPI email: exports signups.csv/revenue.csv every Monday, hand-writes Chart.js JSON per CSV and curls /v1/chart; templates break on column renames; pays again for identical charts; never uses the free share re-render for Tuesday corrections.
- Tomás, platform engineer, docs-as-code repo with ~80 .mmd/.d2/.puml/.dot files: CI needs mmdc+Chromium, the d2 binary and a PlantUML jar, re-renders everything each run, no record of stale outputs.
- Priya, e-commerce ops lead: ZPL templates previewed in Labelary (ZPL only), TSC conversions by hand, bad templates found at the printer; SKU barcodes from a spreadsheet and an unstyled python-barcode script. Wants one pass that says "these template files are valid and contain X" before the Friday print run.
- Jonas, automation engineer: agents call the ChartQuery MCP with share=true and paste view_url links into Slack; links die after 3 days, nobody knows which are live; no per-endpoint spend view.

## Candidates (pre-cut)
1 plot (CSV/JSON to Chart.js config to image, reuse by canonical hash) — Maya — (a)(b)
2 build (incremental diagram folder build, engine by extension, source-sha state) — Tomás — (a)(b)
3 codes (bulk QR/barcode from CSV) — Priya — (a)(e) — killed: duplicates absorbed batch
4 label lint (validate+parse per printer file, non-zero exit) — Priya — (a)(b)
5 shares (local ledger of shares with expiry, --markdown) — Jonas, Maya — (a)(c)
6 refill (free re-render of a shared chart with new CSV data via public render overrides) — Maya, Jonas — (b)(e)
7 spend (ledger by endpoint + /v1/usage) — Jonas — (a)(c)
8 estimate — killed: build --dry-run and batch --max-credits cover it
9 renders find — killed: framework search
10 reuse lookup — killed: built into plot/build
11 label port — killed: one-off migration, 8+ credits per file
12 embed snippet — folded into shares --markdown
13 barcode check — killed: speculative, API validates with soft_fail
14 diagram draft (AI) — killed: AI endpoints, GET /v1/diagram/ai 405
15 build-status — folded into build --dry-run
16 plot --diff — killed: byte drift may be renderer metadata

## Survivors and kills
### Survivors
| # | Feature | Command | Score | Persona | Buildability | Long Description |
|---|---------|---------|-------|---------|--------------|------------------|
| 1 | CSV/JSON to chart with reuse | plot | 10/10 | Maya | hand-code | Use this command to render a new chart from a CSV/JSON file or a Chart.js config. Do NOT use this command to update an existing shared chart with new numbers; use 'refill' instead (free while the share is alive). |
| 2 | Incremental diagram folder build | build | 10/10 | Tomás | hand-code | none |
| 3 | Free re-render of a shared chart with new data | refill | 9/10 | Maya, Jonas | hand-code | Use this command to update a chart that was already rendered with --share, using new labels or data, for free. Do NOT use this command for a new chart or a config change beyond title, labels, data1 and size; use 'plot' instead. |
| 4 | Share ledger with expiry | shares | 7/10 | Jonas, Maya | hand-code | none |
| 5 | Credit spend breakdown | spend | 7/10 | Jonas | hand-code | none |
| 6 | Printer command lint | label lint | 7/10 | Priya | hand-code | none |

### Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| codes | duplicates absorbed batch | plot |
| estimate | build --dry-run + batch --max-credits | spend |
| renders find | framework search | shares |
| reuse | built into plot/build | plot |
| label port | not weekly, 8+ credits/file | label lint |
| embed | shares --markdown | shares |
| barcode check | speculative, API validates | label lint |
| diagram draft | AI endpoints, GET 405 | build |
| build-status | build --dry-run | build |
| plot --diff | not verifiable | plot |
