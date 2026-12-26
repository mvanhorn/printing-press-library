# ChartQuery absorb manifest

Sources: @chartquery/cli (Node, 20 endpoint commands + endpoints + request, files with -o), ChartQuery MCP server (tools chart, chart_ai, chart_render, chart_view, diagram, diagram_ai, diagram_render, diagram_view, qrcode, barcode, label, label_compile, label_convert, label_parse, label_validate, label_render, label_view, usage, stats, jobs), official SDKs (python/node/go/ruby/php/java/dotnet: endpoint methods, GET or POST, binary responses, wait for job, batch with concurrency, retries incl. 401 rate-limit). Competitors outside the brand: QuickChart (Chart.js URL API, QR), Image-Charts, Kroki + kroki-cli (diagram server), mermaid-cli mmdc (needs Chromium), d2 CLI, PlantUML jar, Labelary (ZPL preview), python-barcode / qrcode / bwip-js (local, no ZPL/labels).

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Chart.js config to image (GET query or POST body; the CLI sends POST) | @chartquery/cli chart; MCP chart; SDK chart(); QuickChart | (generated endpoint) chart create | binary to -o with extension from content type; reuse of identical renders |
| 2 | Chart from a prompt (AI) | @chartquery/cli chart-ai; MCP chart_ai; SDK chart_ai() | (generated endpoint) chart ai | 10-credit cost shown in help |
| 3 | Diagram from source (mermaid, d2, plantuml, graphviz...) | @chartquery/cli diagram; MCP diagram; Kroki; mmdc; d2 | (generated endpoint) diagram create | no Chromium/JVM; --type/--query or POST source |
| 4 | Diagram from a prompt (AI) | @chartquery/cli diagram-ai; MCP diagram_ai | (generated endpoint) diagram ai | POST only (GET /v1/diagram/ai answers 405) |
| 5 | Styled QR code | @chartquery/cli qrcode; MCP qrcode; QuickChart QR; python qrcode | (generated endpoint) qrcode | every styling param as a flag |
| 6 | Barcode (25+ symbologies) | @chartquery/cli barcode; MCP barcode; bwip-js | (generated endpoint) barcode | every styling param as a flag |
| 7 | Thermal label preview | @chartquery/cli label; MCP label; Labelary | (generated endpoint) label preview | GET query or POST body |
| 8 | Compile label to TSC/ZPL/EPL | @chartquery/cli label-compile; MCP label_compile | (generated endpoint) label compile | printer commands to stdout or file |
| 9 | Convert printer command languages | @chartquery/cli label-convert; MCP label_convert | (generated endpoint) label convert | --from/--to |
| 10 | Parse printer commands | @chartquery/cli label-parse; MCP label_parse | (generated endpoint) label parse | elements JSON, --select |
| 11 | Validate printer commands | @chartquery/cli label-validate; MCP label_validate | (generated endpoint) label validate | non-zero exit on errors |
| 12 | View/render saved chart, diagram, label by id (public, free) | @chartquery/cli chart-render/-view, diagram-render/-view, label-render/-view; MCP *_render/*_view | (generated endpoint) chart render | template overrides on chart render |
| 13 | Usage and credits | @chartquery/cli usage; SDK usage() | (generated endpoint) usage | free |
| 14 | Engine/endpoint health | @chartquery/cli stats; SDK stats() | (generated endpoint) stats | 403 explained as per-account feature gate |
| 15 | Async job poll | @chartquery/cli jobs; SDK jobs() | (generated endpoint) chartquery-jobs | free polling |
| 16 | Wait for an async job until terminal | SDK wait_for_job() | chartquery-pp-cli wait | progress on stderr, timeout, exit code per terminal status |
| 17 | Shared params fields / is_async / soft_fail / share | spec; @chartquery/cli flags | (behavior in chartquery-pp-cli chart create) --fields, --is-async, --soft-fail, --share on every renderer | consistent across endpoints |
| 18 | Retries on 408/429/5xx and 401 "Rate limit exceeded" | SDKs | (behavior in chartquery-pp-cli chart create) generated client retry/backoff + rate-limit-aware 401 hint | shared by all commands |
| 19 | Raw request to any path, binary out | @chartquery/cli request | chartquery-pp-cli request | GET/POST, --param k=v or JSON body, binary to -o |
| 20 | List commands and their HTTP paths | @chartquery/cli endpoints | (behavior in chartquery-pp-cli which) framework capability index | natural-language lookup |
| 21 | Concurrent batch helper | SDK batch() | chartquery-pp-cli batch | any renderer, bounded --concurrency, resume, --max-credits, reuse, manifest |

Spec shaping (research copy chartquery-spec.json): GET twins of chart, chart AI, diagram, label preview, QR code and barcode are dropped (each POST twin takes the same parameters as a JSON body; the SDKs expose GET/POST as a transport choice). `GET /v1/diagram/ai` is dropped because it answers 405 "Use POST". Renderers are marked non-mutating (`x-pp-mutation: false`): they create nothing except an optional 3-day share.

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Score | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|-------|------------------------|------------------|
| 1 | CSV/JSON to chart with reuse | chartquery-pp-cli plot | hand-code | 10/10 | Builds the Chart.js config from file columns (type, x, y list, title), renders through /v1/chart and records the render by canonical hash; an identical request returns the stored file for 0 credits | Use this command to render a new chart from a CSV/JSON file or a Chart.js config. Do NOT use this command to update an existing shared chart with new numbers; use 'refill' instead (free while the share is alive). |
| 2 | Incremental diagram folder build | chartquery-pp-cli build | hand-code | 10/10 | Walks a folder, maps extension to engine (.mmd mermaid, .d2, .puml plantuml, .dot/.gv graphviz, .dbml), renders only sources whose sha changed since the last build (local build state), writes outputs next to sources; --dry-run lists stale files and credits | none |
| 3 | Free re-render of a shared chart with new data | chartquery-pp-cli refill | hand-code | 9/10 | Maps CSV columns or flags onto the title/labels/data1/size/format overrides of the public chart render by id (no key, 0 credits), resolves the share from the local ledger and warns on expiry | Use this command to update a chart that was already rendered with --share, using new labels or data, for free. Do NOT use this command for a new chart or a config change beyond title, labels, data1 and size; use 'plot' instead. |
| 4 | Share ledger with expiry | chartquery-pp-cli shares | hand-code | 7/10 | Every --share render is recorded (id, kind, view/render/embed URLs, expires_at); lists live, expired and --expiring shares with --markdown embed snippets; the API has no list endpoint | none |
| 5 | Credit spend breakdown | chartquery-pp-cli spend | hand-code | 7/10 | Local ledger of every billable call (paid vs reused) grouped by endpoint/kind/day, joined with live /v1/usage credits and period | none |
| 6 | Printer command lint | chartquery-pp-cli label lint | hand-code | 7/10 | Runs validate and parse (1 credit each) over many printer command files, prints per-file issues and element counts, exits non-zero when any file has errors | none |

No stubs. Personas and killed candidates: see the novel-features-brainstorm file in this folder.
Manifest transcendence rows: 6 planned, all hand-code. Phase 3 will not pass until all 6 ship.
