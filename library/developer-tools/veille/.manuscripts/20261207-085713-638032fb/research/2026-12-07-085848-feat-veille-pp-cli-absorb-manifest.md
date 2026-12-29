# Veille absorb manifest

Sources: @veilleio/cli (Node, 11 endpoint commands + endpoints + request + --params), @veilleio/mcp (endpoint tools), official SDKs (python/node/go/ruby/php/java/dotnet: endpoint methods, wait_for_job, batch, retries incl. 401 rate-limit), langchain-veille / crewai-veille / dify-plugin-veille tools (email, domain, ip, phone, vat, iban checks). Competitors outside the brand: IPQualityScore (bulk CSV for email/phone/IP, no VAT/IBAN), Cloudmersive (email/phone/VAT/IP), SendGrid bulk email validation (web upload), reacher check-if-email-exists and AfterShip email-verifier (local SMTP), python-stdnum (offline checksums).

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Email validation (disposable, role, relay, webmail, DNS, risk score) | @veilleio/cli intelligence-email; @veilleio/mcp; SDK intelligence_email(); langchain/crewai/dify veille_email_check | (generated endpoint) intelligence email | --select projection, answer stored locally for reuse/history |
| 2 | Email qualification (SMTP inbox, catch-all, verdict) | @veilleio/cli intelligence-emailq; SDK intelligence_emailq() | (generated endpoint) intelligence emailq | stored locally; verdict reused by batch/clean |
| 3 | Phone validation (carrier, line type, virtual/disposable, risk) | @veilleio/cli intelligence-phone; SDK; langchain/crewai veille_phone_check | (generated endpoint) intelligence phone | E.164 hint on missing + |
| 4 | IP reputation (VPN/proxy/Tor/datacenter, ASN, geo, threat score) | @veilleio/cli intelligence-ip; SDK; langchain/crewai veille_ip_check | (generated endpoint) intelligence ip | stored locally |
| 5 | Domain validation (+ certificate transparency) | @veilleio/cli intelligence-domain; SDK; langchain/crewai veille_domain_check | (generated endpoint) intelligence domain | --certificate-transparency flag |
| 6 | EU VAT validation via VIES (company name, address) | @veilleio/cli vat; SDK vat(); langchain/crewai veille_vat_check | (generated endpoint) vat | stored locally for recheck |
| 7 | IBAN validation (BIC, bank, SEPA) | @veilleio/cli vat-iban; SDK vat_iban(); langchain/crewai veille_iban_check | (generated endpoint) vat iban | stored locally |
| 8 | ECB exchange rates | @veilleio/cli vat-rates; SDK vat_rates() | (generated endpoint) vat rates | --base/--symbols |
| 9 | Usage and credits | @veilleio/cli usage; SDK usage() | (generated endpoint) usage | free; --select credits |
| 10 | Engine/endpoint health | @veilleio/cli stats; SDK stats() | (generated endpoint) stats | 403 explained as a per-account feature gate |
| 11 | Async job poll | @veilleio/cli jobs; SDK jobs() | (generated endpoint) jobs | free polling |
| 12 | Wait for an async job until terminal | SDK wait_for_job() | veille-pp-cli wait | progress on stderr, --wait-timeout, exit code per terminal status |
| 13 | Concurrent batch helper | SDK batch() | veille-pp-cli batch | any check kind, bounded --concurrency, resume, --max-credits, reuse of recent answers, JSONL/CSV out |
| 14 | Shared params fields / is_async / soft_fail | spec; @veilleio/cli flags | (behavior in veille-pp-cli vat) --fields, --is-async, --soft-fail on every billable endpoint | consistent across endpoints |
| 15 | Retries on 408/429/5xx and 401 "Rate limit exceeded" | SDKs | (behavior in veille-pp-cli vat) generated client retry/backoff + rate-limit-aware 401 hint | shared by all commands |
| 16 | Raw request to any path, JSON params from stdin/file | @veilleio/cli request, --params - | veille-pp-cli request | GET/POST with --param k=v or a JSON body |
| 17 | List commands and their HTTP paths | @veilleio/cli endpoints | (behavior in veille-pp-cli which) framework capability index | natural-language lookup |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Score | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|-------|------------------------|------------------|
| 1 | Sign-up verdict | veille-pp-cli signup | hand-code | 10/10 | Fuses email + IP (+ phone) answers, fresh or reused from the local store, into one allow/review/block verdict with reasons; the API and every existing tool return one raw document per value | Use this command for one sign-up (an email, optionally with IP and phone) to get one allow/review/block verdict with reasons. Do NOT use this command for a list of emails; use 'clean' instead. |
| 2 | Verdict-split list clean | veille-pp-cli clean | hand-code | 10/10 | Dedups by normalized email, reuses stored verdicts, and writes one file per verdict with a credit cap; no endpoint takes a list | Use this command to split an email list into verdict files (valid/risky/invalid/disposable), de-duplicated by normalized email. Do NOT use this command for phone, IP, domain, VAT or IBAN lists, or when you want raw per-line JSONL verdicts; use 'batch' instead. |
| 3 | Supplier KYB cross-check | veille-pp-cli kyb | hand-code | 9/10 | Joins VIES and IBAN answers per vendor row and flags country mismatch, non-SEPA IBAN and supplier-name vs VIES company-name mismatch | Use this command for a vendor file of VAT numbers and IBANs being checked for onboarding or invoicing. Do NOT use this command to re-verify suppliers already in the local store; use 'recheck' instead. |
| 4 | Drift re-check | veille-pp-cli recheck | hand-code | 9/10 | Re-runs stored checks past a cutoff and diffs each answer against the previous one (VAT valid flip, company renamed, domain turned disposable, risk jump); drift only exists across time | Use this command to re-verify values already checked and report what changed since the last check. Do NOT use this command for values never checked before; use 'kyb' for VAT/IBAN vendor files or 'batch' for other kinds. |
| 5 | Credit spend and run-out | veille-pp-cli spend | hand-code | 8/10 | Local ledger of every billable call (paid vs reused) joined with live usage to project the run-out date against the renewal date | Use this command to see credits already spent, saved by reuse, and the projected run-out date. Do NOT use this command to ask whether a planned list fits the remaining credits; use 'preflight' instead. |
| 6 | Batch preflight go/no-go | veille-pp-cli preflight | hand-code | 7/10 | Prices a planned list after dedup and local reuse, then checks it against live credits, per-key quotas and engine health; exits non-zero on no-go and spends nothing | Use this command to check whether a planned list fits the remaining credits and quotas before running it. Do NOT use this command to report credits already spent; use 'spend' instead. |
| 7 | ASN abuse rollup | veille-pp-cli asn | hand-code | 7/10 | Aggregates stored IP verdicts by ASN with VPN/proxy/Tor/datacenter/abuser counts and threat stats, lists unchecked IPs from a log extract, emits a blocklist; no API call | Use this command to roll up IPs already checked into an ASN report or a blocklist. Do NOT use this command to check new IPs (it never calls the API); use 'batch' with kind ip first. |

No stubs. Killed candidates and personas: see the novel-features-brainstorm file in this folder.
Manifest transcendence rows: 7 planned, all hand-code. Phase 3 will not pass until all 7 ship.
