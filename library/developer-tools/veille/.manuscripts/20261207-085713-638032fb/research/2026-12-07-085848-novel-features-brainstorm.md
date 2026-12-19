# Veille novel-features brainstorm (subagent output, 2026-12-07)

## Customer model

The brief has a `## User Vision` section (source e applies); no `## Codebase Intelligence` (source f does not).

**Persona 1: Ines, trust & safety lead at a B2B SaaS (sign-up triage; also stands for the agents in her sign-up pipeline)**
- Today: pastes the email into the dashboard or `@veilleio/cli intelligence-email`, then the IP, sometimes the phone; three JSON documents (risk_score, threat_score, disposable, is_vpn, is_virtual) combined in her head; cannot tell whether she has seen this email or IP before.
- Weekly ritual: several times a day, plus a weekly review of flagged accounts, she decides allow/review/block for each escalated sign-up (Top Workflow 1).
- Frustration: no single verdict exists; the official CLI and MCP are endpoint mirrors, so every triage is 2-3 calls reasoned by hand.

**Persona 2: Marc, growth/CRM ops before campaigns**
- Today: exports a lead CSV, dedups in a spreadsheet, uploads to a web bulk validator or loops over `@veilleio/cli`, sorts keep/drop by hand; pays again for addresses checked last week; cannot tell whether credits cover the list.
- Weekly ritual: each campaign cycle cleans the outgoing list into valid / risky / invalid / disposable and imports only the valid ones (Top Workflow 2).
- Frustration: splitting by verdict and dedup by normalized email is manual; pays twice; no credit guard.

**Persona 3: Claire, finance/back-office (supplier KYB and invoicing)**
- Today: vendor spreadsheet with VAT and IBAN columns; VIES web form one by one, IBAN on another site, copies company name and bank by hand; python-stdnum gives only checksums; no record of which supplier's VAT was valid at onboarding and is invalid now.
- Weekly ritual: checks new suppliers weekly, re-checks existing ones before paying invoices (Top Workflow 3).
- Frustration: re-verification; nothing says which supplier changed (VAT deregistered, company renamed, IBAN country differs from VAT country).

**Persona 4: Yanis, fraud analyst / on-call engineer triaging IPs from logs**
- Today: greps suspicious IPs from access logs, runs lookups one at a time, pastes asn.org/is_vpn/is_proxy/is_tor/is_datacenter into a spreadsheet pivot.
- Weekly ritual: weekly abuse review, scores flagged IPs and rolls them up by ASN to decide what to rate-limit or block (Top Workflow 4).
- Frustration: the ASN rollup is the useful answer and no tool gives it.

## Candidates (pre-cut)

| # | Name | Command | Description | Persona | Source | Long Description |
|---|------|---------|-------------|---------|--------|------------------|
| 1 | Sign-up verdict | signup --email --ip [--phone] | email (3) + IP (2) + optional phone (1) fused into allow/review/block with reasons; reuses stored answers younger than --max-age; auto | Ines | (a),(b) | Use this command for one sign-up (an email, optionally with IP and phone) to get one allow/review/block verdict with reasons. Do NOT use this command for a list of emails; use 'clean' instead. |
| 2 | List clean | clean leads.csv --column email --out-dir ./clean --max-credits 500 | normalize + dedup, emailq (or --engine email), reuse stored verdicts, valid/risky/invalid/disposable/unknown files + summary, --fix-typos; auto | Marc | (a),(b) | Use this command to split an email list into verdict files (valid/risky/invalid/disposable), de-duplicated by normalized email. Do NOT use this command for phone, IP, domain, VAT or IBAN lists, or when you want raw per-line JSONL verdicts; use 'batch' instead. |
| 3 | Supplier KYB | kyb vendors.csv --vat-column vat --iban-column iban --name-column supplier | VAT (1) + IBAN (1) per row, company_name/bank_name/bic recorded, flags VAT country != IBAN country, non-SEPA, name != VIES company_name (token overlap); auto | Claire | (a),(b),(c) | Use this command for a vendor file of VAT numbers and IBANs being checked for onboarding or invoicing. Do NOT use this command to re-verify suppliers already in the local store; use 'recheck' instead. |
| 4 | Drift re-check | recheck --kind vat --older-than 30d [--dry-run] | re-runs stored checks older than N days, diffs new vs previous (valid flip, company_name, disposable, risk delta); --dry-run lists due + cost offline; live | Claire, Ines | (a),(c) | Use this command to re-verify values already checked and report what changed since the last check. Do NOT use this command for values never checked before; use 'kyb' for VAT/IBAN vendor files or 'batch' for other kinds. |
| 5 | Credit spend | spend --since 30d --by endpoint | ledger rollup paid vs saved by reuse, joined with free /v1/usage to project run-out; local (+ free live usage) | Marc, all | (c),(e) | Use this command to see credits already spent, saved by reuse, and the projected run-out date. Do NOT use this command to ask whether a planned list fits the remaining credits; use 'preflight' instead. |
| 6 | Batch preflight | preflight emailq leads.csv --column email | dedup, subtract stored answers within --max-age, price the rest, compare with /v1/usage quotas and /v1/stats health; go/no-go exit; 0 credits | Marc | (a),(e) | Use this command to check whether a planned list fits the remaining credits and quotas before running it. Do NOT use this command to report credits already spent; use 'spend' instead. |
| 7 | ASN rollup | asn --since 7d [--from ips.txt] [--emit ips --min-threat 75] | group stored IP checks by asn, flag counts, max/avg threat; --from lists unchecked IPs; --emit ips blocklist; local | Yanis | (a),(c) | Use this command to roll up IPs already checked into an ASN report or a blocklist. Do NOT use this command to check new IPs (it never calls the API); use 'batch' with kind ip first. |
| 8 | Credit estimate | estimate <kind> <file> | credits needed after dedup/reuse; local | Marc | (e) | none |
| 9 | Input history | history jane.doe@example.com | timeline of stored checks for one input; local | Ines | (c) | none |
| 10 | Currency convert | convert 1250 USD EUR | ECB conversion with daily snapshot; auto | Claire | (b) | none |
| 11 | Sign-up blocklist | blocklist --kinds domain,ip | disposable/relay domains and Tor/VPN/proxy IPs as plain lines; local | Ines | (c) | none |
| 12 | Typo fix | typos leads.csv | apply did_you_mean; local | Marc | (b) | none |
| 13 | Watch | watch --kind vat --every 24h | background re-check loop | Claire | (a) | none |
| 14 | Offline normalize | normalize leads.csv | local Gmail dot/plus folding; computed | Marc | (b) | none |
| 15 | MX provider segments | providers --since 30d | group stored email checks by dns.mx_providers; local | Marc | (c) | none |
| 16 | Verdict transitions log | changes --since 30d | offline list of transitions from re-checks; local | Claire | (c) | none |

Inline checks: no LLM dependency (signup reasons are fixed thresholds, kyb name match is token overlap); no external service; no auth gap (preflight tolerates the stats 403); watch cut for scope creep; normalize cut for reimplementation/verifiability; local reads drain rows before writes; API-calling commands upsert after each call, never inside an open BeginTx.

## Survivors and kills

Forced answers (weekly use / wrapper vs leverage / transcendence / sibling kill / buildability / Long validity) were answered yes / leverage / proven / named / hand-code / valid for all seven survivors; billable calls on the happy path: signup 2 (0 on reuse), clean 1-2, kyb 2, recheck 0 dry-run or 1 with --limit 1, spend 0, preflight 0, asn 0.

### Survivors

| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|------------------|
| 1 | Sign-up verdict | signup | 10/10 | hand-code | email + ip (+ phone) or stored answers within --max-age; fixed thresholds on risk_score, disposable, relay_domain, is_tor/is_vpn/is_proxy/threat_score, is_virtual/is_disposable | Top Workflow 1; Build Priority 3; official CLI/MCP have no verdicts | (row 1 above) |
| 2 | Verdict-split list clean | clean | 10/10 | hand-code | dedup by lowercase then normalized_email; reuse; emailq qualification or email risk buckets; one file per verdict + summary | Top Workflow 2; Build Priority 4 | (row 2 above) |
| 3 | Supplier KYB cross-check | kyb | 9/10 | hand-code | /v1/vat + /v1/vat/iban per row or reuse; country mismatch, non-SEPA, name overlap | Top Workflow 3 | (row 3 above) |
| 4 | Drift re-check | recheck | 9/10 | hand-code | drain stored checks older than cutoff, re-call, diff, store; --dry-run local | Top Workflow 3; Product Thesis | (row 4 above) |
| 5 | Credit spend and run-out | spend | 8/10 | hand-code | ledger rollup paid vs reused + free /v1/usage run-out projection | User Vision; Build Priority 5 | (row 5 above) |
| 6 | Batch preflight go/no-go | preflight | 7/10 | hand-code | dedup, subtract stored, price, compare with usage quotas + stats health, exit non-zero on no-go | Top Workflow 5 | (row 6 above) |
| 7 | ASN abuse rollup | asn | 7/10 | hand-code | group stored IP checks by asn, flag counts, threat stats; --from, --emit ips | Top Workflow 4 | (row 7 above) |

### Killed candidates

| Feature | Kill reason | Closest surviving sibling |
|---------|-------------|---------------------------|
| estimate | strict subset of preflight without the account check | preflight |
| history | framework search covers stored lookups, signup shows prior verdicts, recheck covers change over time | recheck |
| convert | thin wrapper over vat rates plus multiplication, tangential | kyb |
| blocklist | speculative; IP half covered by asn --emit ips | asn |
| typos | one flag's worth, folded into clean --fix-typos | clean |
| watch | scope creep (background process); recheck from cron covers it | recheck |
| normalize | reimplements normalized_email with rules that can disagree | clean |
| providers | no evidence of demand | clean |
| changes | duplicates recheck output | recheck |
