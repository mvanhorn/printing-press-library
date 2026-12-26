# ChartQuery CLI Brief

## API Identity
- Domain: image generation on demand. One REST API (https://api.chartquery.com) that renders Chart.js charts (config in, PNG/SVG/PDF out), charts from a plain-English prompt (AI), diagrams from source (mermaid, d2, plantuml, graphviz and other Kroki-style engines), diagrams from a prompt (AI), styled QR codes (dot styles, colors, error correction, SVG/PNG), barcodes (25+ symbologies: code128, EAN-13, ITF-14, GS1-128, postal), and thermal labels (preview a label layout, compile it to TSC/ZPL/EPL printer commands, parse, validate and convert printer command languages).
- Sharing: any render with `share=true` answers JSON `{id, view_url, embed_url, render_url, expires_in: "3 days"}`; `/v1/{chart,diagram,label}/view/{id}` and `/render/{id}` are public and free (no key). `/v1/chart/render/{id}` accepts template overrides (`title`, `labels`, `data1`, `width`, `height`, `format`), so a saved chart can be re-rendered with new data for free until it expires.
- Users: developers embedding charts in emails, reports and Slack/Markdown (no headless browser), docs-as-code teams rendering mermaid/d2/plantuml sources, ops/e-commerce teams printing QR codes, barcodes and shipping labels in bulk, and agents that need a picture from data or a sentence.
- Data profile: binary images (PNG/SVG/PDF) per call; small JSON for shares, label parse/validate/compile results, usage, stats and async jobs.
- Homepage: https://www.chartquery.com (dashboard https://app.chartquery.com, OpenAPI https://app.chartquery.com/openapi). Part of the webapi group (same vendor stack as Veille, CaptureKit, HuntAPI, Autom, Piloterr).

## Reachability Risk
- Low. Official documented API, OpenAPI 3.1 spec (webapi-sdk `_generator/openapi/chartquery.json`, 27 operations: 12 GET/POST pairs or singles for render, 3 public view/render-by-id, usage, stats, jobs). Auth: `x-api-key` header (securityScheme ApiKeyAuth, no top-level `security`; the research copy adds it). Env var: CHARTQUERY_API_KEY (official Node CLI @chartquery/cli, MCP server and all SDKs).
- Known broken endpoint: `GET /v1/diagram/ai` is documented but answers 405 "Use POST" (treg run 2026-12-03, tracking.json api_fixes). The CLI sends diagram AI as POST only; GET stays out of every happy path.
- Cloudflare in front of api.chartquery.com blocks the default Python-urllib User-Agent (403, error 1010). The Go client sends its own `chartquery-pp-cli/<version>` UA.
- Pricing page says 5 credits for a QR code or barcode, the API charges 3 (spec says 3). The CLI's credit table follows the spec.
- `/v1/stats` is enabled per account: 403 means "contact support". 401 also covers rate limiting; 402 = out of credits.
- `is_async=true` turns a call into a job polled free on `GET /v1/jobs/{id}`.
- Probe-safe endpoint: `GET /v1/usage` (free, account-scoped). Unauthenticated probe on 2026-12-09: 401 `{"error":"Invalid API Key"}` (JSON).

## API surface and credits (spec)
- chart GET/POST 5; chart AI GET/POST 10; diagram GET/POST 5; diagram AI POST 10 (GET broken, 10); qrcode GET/POST 3; barcode GET/POST 3; label preview GET/POST 3; label compile 3; label convert 5; label parse 1; label validate 1.
- Free: usage, stats, jobs, chart/diagram/label view and render by id (public).
- Shared params: `fields`, `is_async`, `soft_fail`; `share` on every renderer.

## Top Workflows
1. Data to picture: a CSV/JSON series (or a Chart.js config file) to a PNG/SVG chart in one command, with sensible defaults, file naming, and no repayment when the same chart was already rendered.
2. Docs-as-code: render every `.mmd`, `.d2`, `.puml`, `.dot` file of a docs folder to SVG/PNG next to it, only the ones whose source changed since the last build.
3. Bulk codes: a CSV of SKUs/URLs to one QR code or barcode file each, with concurrency, a credit cap, resume, and a manifest.
4. Labels: validate/parse/convert printer commands and preview or compile a label layout before sending it to a Zebra/TSC printer.
5. Shares: render once with `share`, then reuse the free public render URL (with template overrides) until it expires; keep track of what expires when.
6. Account hygiene: credits left, burn per endpoint, estimated cost before a batch.

## Table Stakes
- Every endpoint as a command (chart, chart-ai, diagram, diagram-ai, qrcode, barcode, label preview/compile/convert/parse/validate, view/render by id, usage, stats, jobs) with flags named after API params; binary output to `-o/--output`; `--json`, `--select`, `--soft-fail`, `--is-async`.
- Async: wait for a job. Retries on 408/429/5xx and on the 401 "Rate limit exceeded" message; typed exit codes for 401/402/403.
- Raw `request`, endpoint list.
- Competitors: the official @chartquery/cli (Node, thin endpoint mirror + `request` + `endpoints`, files with `-o`; no batch, no reuse, no folder build, no CSV), the ChartQuery MCP server, the SDKs. Outside the brand: QuickChart (Chart.js URL API, QR; quickchart-js), Image-Charts, Kroki (diagram server; kroki-cli), mermaid-cli (`mmdc`, needs Chromium), d2 CLI, PlantUML jar, Labelary (ZPL preview only), python-barcode/qrcode (local, no styling or ZPL), bwip-js.

## Data Layer
- Primary entities: renders (kind, canonical request hash, format, file path, bytes sha256, credits, rendered_at), shares (id, kind, view/render URLs, expires_at), a credit ledger of every billable call (endpoint, credits, reused flag), build state for docs folders (source path, source sha, output path), jobs.
- Sync cursor: none server-side (no list endpoints). The store records what this CLI rendered so reuse, spend, shares and incremental builds work offline.
- FTS/search: chart titles, prompts, diagram sources, QR/barcode data, share ids.

## User Vision
- The user owns ChartQuery and lists each brand's CLI in printing-press-library (Autom #2471, HuntAPI #2531, Piloterr #2591 merged; Veille in review). Live tests are run by the user with their own key (CHARTQUERY_API_KEY); the agent never reads the keys file and never calls the API with a key. Calls cost 1-10 credits; the live matrix keeps billable calls to one per endpoint and avoids AI endpoints where a cheaper one proves the path.

## Product Thesis
- Name: chartquery-pp-cli ("ChartQuery")
- Why it should exist: one Go binary that turns data files and diagram sources into images: CSV to chart, a docs folder of diagram sources rebuilt incrementally, bulk QR/barcode sheets from a CSV with a credit cap and resume, label lint/convert for thermal printers, free re-renders through shares, and a local ledger so the same image is never paid twice. No Node, no Chromium; agent-native output and an MCP surface.

## Build Priorities
1. Endpoint mirror with binary output handling (`-o`, content-type based extension, stdout when piped).
2. `plot`: CSV/JSON to Chart.js config to image (type, x column, y columns), reuse of identical renders.
3. `build`: render a folder of diagram sources incrementally (engine from extension).
4. `codes`: bulk QR/barcode from a CSV with concurrency, --max-credits, resume, manifest.
5. `label lint`, `shares`, `refill` (free template re-render), `spend`, `wait`, `estimate`.

## Example inputs (spec examples)
- chart {"type":"bar","title":"Q1 revenue","format":"png","data":{"labels":["Jan","Feb","Mar"],"datasets":[{"label":"Revenue","data":[12,15,9]}]}}; diagram mermaid "graph TD; Start-->Review-->Done"; QR https://example.com; barcode ORDER-1042 code128; chart AI "Bar chart of Q1 revenue: Jan 12, Feb 15, Mar 9"; label {"width":40,"height":30,"unit":"mm","language":"zpl","elements":[{"type":"text","content":"ACME","x":10,"y":10,"size":2}]}.

## Reachability Gate
- Decision: PASS
- Evidence: `GET https://api.chartquery.com/v1/usage` without a key answered 401 `{"error":"Invalid API Key"}` (JSON, curl User-Agent, no bot challenge). Public `GET /v1/diagram/view/<unknown id>` answered 410 text/html.
