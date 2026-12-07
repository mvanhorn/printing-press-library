# Veille CLI Brief

## API Identity
- Domain: fraud prevention and data validation. One REST API (https://api.veille.io) that scores emails (syntax, disposable, role, relay, public webmail, DNS/MX/SPF/DMARC, gravatar, 0-100 risk), qualifies email deliverability (SMTP inbox check, catch-all, verdict valid/invalid/risky/disposable/unknown), validates domains (disposable/webmail/relay/education flags, DNS health, WHOIS, domain age, optional certificate transparency), phone numbers (E.164, carrier, line type, virtual/disposable/spam, risk), IP reputation (VPN, proxy, Tor, datacenter, abuser, crawler, ASN, geolocation, threat score), EU VAT numbers against VIES (company name and address), IBANs (BIC, bank, SEPA zone), and ECB exchange rates.
- Users: SaaS teams blocking fake sign-ups and bots, growth/CRM teams cleaning lead and mailing lists before a campaign, finance/back-office teams checking supplier VAT numbers and IBANs (KYB, invoicing), fraud analysts triaging IPs, and agents that need a quick "is this real?" answer.
- Data profile: one JSON verdict document per input value (email, domain, phone, IP, VAT, IBAN); low-cardinality account data (usage, credits, quotas, rate limits); daily ECB rate tables; optional async jobs.
- Homepage: https://www.veille.io (dashboard https://app.veille.io, OpenAPI https://app.veille.io/openapi). Part of the webapi group (same vendor stack as CaptureKit, HuntAPI, Autom, Piloterr).

## Reachability Risk
- Low. Official documented API with an OpenAPI 3.1 spec (webapi-sdk `_generator/openapi/veille.json`, 11 GET operations). Auth: `x-api-key` header (securityScheme ApiKeyAuth). The spec declares the scheme but no top-level `security` requirement, so the research copy adds `security: [{ApiKeyAuth: []}]`. Env var: VEILLE_API_KEY (official Node CLI @veilleio/cli, MCP server @veilleio/mcp and all SDKs).
- Cloudflare in front of api.veille.io blocks the default Python-urllib User-Agent (403, error 1010). The Go client must send its own `User-Agent` (the generated `veille-pp-cli/<version>` UA is fine).
- `/v1/stats` is enabled per account: HTTP 403 means "contact support to activate it". Treat it as a feature gate, not an auth failure.
- 401 also covers rate limiting ("Rate limit exceeded" message), and per-key quota errors end with "quota daily/weekly/monthly": the CLI must not call the key bad in those cases. 402 = out of credits.
- Server-side limit of about 60 s per synchronous call; `is_async=true` turns any call into a job polled free on `GET /v1/jobs/{id}`.
- Probe-safe endpoint: `GET /v1/usage` (free, account-scoped).

## API surface (11 operations, all GET)
- `/v1/intelligence/email?query=` 3 credits; `/v1/intelligence/emailq?query=` 5 credits; `/v1/intelligence/phone?query=` 1 credit (experimental); `/v1/intelligence/ip?query=` 2 credits; `/v1/intelligence/domain?query=&certificate_transparency=` 2 credits; `/v1/vat?query=` 1 credit; `/v1/vat/iban?query=` 1 credit; `/v1/vat/rates?base=&symbols=` 1 credit.
- `/v1/usage` free; `/v1/stats?engine=&path=` free (feature gated); `/v1/jobs/{id}` free poll (Queued | Running | CompletedJob | Error | NotFound | BadRequest).
- Shared params on every billable endpoint: `fields` (dot-notation projection), `is_async` (202 + job_id), `soft_fail` (200 with `error` in body).
- Errors `{ "error": "..." }`: 400, 401 (bad key or rate limit), 402 (credits), 403 (stats gate), 404 (job), 500.

## Top Workflows
1. "Is this sign-up real?": one email (or email + IP + phone) to a single allow/review/block verdict with the reasons, for support and fraud triage.
2. List hygiene before a campaign: a CSV/JSONL/text list of emails checked with bounded concurrency, credit cap, resume, and an output file split by verdict (valid / risky / invalid / disposable), deduplicated by normalized email.
3. Supplier/customer KYB: VAT numbers and IBANs from an invoice or vendor list checked in bulk, with company name and bank recorded, and re-checked later to catch a VAT number that went invalid.
4. IP triage: a list of IPs from logs scored for VPN/proxy/Tor/datacenter with the ASN rollup.
5. Account hygiene: credits left, renewal date, quotas, engine health before a large batch; money amounts converted with ECB rates.

## Table Stakes
- Every endpoint as a typed command (email, emailq, phone, ip, domain, vat, iban, rates, usage, stats, jobs) with flags named after API params; `--json`, `--select`, `--fields`, `--soft-fail`, `--is-async`.
- Async: wait for a job with progress and timeout.
- Retries with backoff on 408/429/5xx and on the 401 "Rate limit exceeded" message; clear exit codes and hints for 401 (bad key vs rate limit), 402 (credits), 403 (stats gate).
- Batch with concurrency (SDK `batch()` helper), raw `request` to any path, list of endpoints (official CLI `endpoints`).
- Competitors: the official @veilleio/cli (Node, thin endpoint mirror + `request` + `endpoints`; no batch, no wait, no history, no verdicts), @veilleio/mcp (endpoint tools), SDKs (batch, wait_for_job, retries). Outside the brand: IPQualityScore (email/phone/IP + bulk CSV API, no VAT/IBAN), Cloudmersive (email/phone/VAT/IP, no IBAN), Abstract API (separate per-product keys), SendGrid bulk email validation (email only, web upload), reacher check-if-email-exists and AfterShip email-verifier (local SMTP probing, email only), python-stdnum (offline checksum only, no registry lookup).

## Data Layer
- Primary entities: checks (kind, normalized input, verdict fields, risk/threat score, full JSON, checked_at), a credit ledger of every billable call (endpoint, credits, reused flag), rate snapshots (base, date, rates), jobs.
- Sync cursor: none server-side (no list endpoints). The store records what this CLI requested, so reuse, history, drift and reports work offline.
- FTS/search: inputs, domains, company names, bank names, carriers, ASN orgs.

## User Vision
- The user owns Veille and submits it to every channel; the CLI must match the bar of the merged HuntAPI (#2531) and Autom (#2471) CLIs and the CaptureKit build. Live tests are run by the user with their own key (VEILLE_API_KEY); the agent never reads the keys file and never calls the API with a key. Calls cost credits (1-5 each), so the live matrix keeps billable calls to one per endpoint and batches capped.

## Product Thesis
- Name: veille-pp-cli ("Veille")
- Why it should exist: one Go binary that turns a list of emails, domains, phones, IPs, VAT numbers or IBANs into verdict files, with batch + resume + credit guard, reuse of recent answers instead of paying twice, drift detection on re-checks (VAT deregistered, domain turned disposable), and a combined sign-up risk verdict. No Node runtime; agent-native output and an MCP surface.

## Build Priorities
1. Endpoint mirror: email, emailq, phone, ip, domain, vat, iban, rates, usage, stats, jobs.
2. `batch <kind>`: list in (args/file/stdin, CSV column), concurrency, resume, --max-credits, reuse of recent local answers, JSONL/CSV out.
3. `signup`: combined email + IP + phone (+ domain) verdict allow/review/block with reasons.
4. `clean`: email list split by verdict into files, dedup by normalized email.
5. `recheck`/drift, `convert` with ECB rates, `wait`, `history`, `spend`.

## Example inputs (spec examples)
- email jane.doe@example.com / contact@airbus.com, VAT FR40303265045, IBAN FR7630006000011234567890189, phone +33612345678, domain tempmail.org, rates base EUR symbols USD,GBP,JPY.

## Reachability Gate
- Decision: PASS
- Evidence: `GET https://api.veille.io/v1/usage` without a key answered 401 `{"error":"Invalid API Key"}` (JSON from curl's own User-Agent, no bot challenge). The key stays with the user, who runs the live matrix.
