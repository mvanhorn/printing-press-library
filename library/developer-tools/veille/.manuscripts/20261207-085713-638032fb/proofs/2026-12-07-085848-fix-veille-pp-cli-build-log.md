# Veille CLI build log (Phase 3)

Manifest transcendence rows: 7 planned, 7 built. Phase 3 completion gate passed
(per-row Cobra resolution for every manifest row + `dogfood --research-dir`
novel_features_check found 7/7, missing none, not skipped).

## Built

Shared layer (hand-written, own files, regen-safe):
- `internal/store/extras.go`: tables `vl_requests` (ledger: path, kind, normalized
  input, status, credits, reused, command, error), `vl_checks` (every successful
  check answer per normalized input with score/valid/verdict and body),
  `vl_changes` (recheck diffs).
- `internal/cli/veille_core.go`: store open, check kinds and prices (email 3,
  emailq 5, phone 1, ip 2, domain 2, vat 1, iban 1; rates 1; usage/stats/jobs
  free), input normalization and local plausibility checks (malformed values
  never cost a call), per-kind verdicts, recording transport (registered with
  `registerClientHook`: typed endpoint commands, hand-written commands and MCP
  tools all feed the ledger and the check history; async job results are filed
  when a poll returns CompletedJob), Veille's 401 "Rate limit exceeded" rewritten
  to 429 so the generated client's backoff retries it, `runCheck` with reuse of
  stored answers, job polling, usage parsing, uncached `veille-jobs` and
  `--is-async` calls (a cached poll would show a stale status), `vat check`
  alias for `vat vat`.
- `internal/cli/helpers.go` (one-line hand edit in `classifyAPIErrorOnly`):
  calls `veilleErrorHint` first: per-key quota 401 -> exit 7 with quota hint,
  402 -> credits hint, 403 on /v1/stats -> plan-feature hint.
- `internal/cli/veille_util.go`: CSV/TSV/plain/stdin input reader (delimiter
  detection, BOM, header aliases per kind), de-duplication, cost planning,
  ordered table/CSV output.

Absorbed (Priority 1): generated endpoint commands for all 11 operations
(rows 1-11), `wait` (row 12), `batch` (row 13, any kind, concurrency, resume
from --out JSONL, --max-credits, --reuse-within, stop on 401/402/429),
shared params on every billable command (row 14, generated), retries incl.
401 rate limit (row 15), `request` (row 16, --param, --params JSON
inline/@file/stdin, GET/POST), `which` (row 17, generated).

Transcendence (Priority 2): `signup`, `clean`, `kyb`, `recheck`, `spend`,
`preflight`, `asn`, all with tests in `internal/cli/veille_test.go`
(normalization, verdicts, signup decision, name matching, supplier
assessment, diffing, ASN roll-up, CSV reading, error hints, runway projection,
and two httptest end-to-end tests proving reuse, typed-command recording,
spend totals and empty-store exit 0).

Flag naming: the hand-written reuse window is `--reuse-within` because the
root already has a persistent `--max-age` (local-store freshness hint) that a
local flag would shadow.

## Live dogfood annotations
`pp:live-happy-path` + cheapest `pp:happy-args`: signup (email+ip, 5 credits or
reused), clean (one email, engine email, 3 credits, --max-credits 3), kyb (one
VAT + one IBAN, 2 credits, --max-credits 2), recheck (--limit 1
--max-credits 1, usually 0). batch (vat, 1 credit or reused). spend, preflight,
asn: free (usage/stats or local only). request: /v1/usage (free).

## Deferred / not built
- Nothing from the manifest. `wait` has no portable job id for live dogfood
  (needs a real `--is-async` job), so its happy path is skipped by design.

## Generator observations
- Generated `rootFlags.maxAge` is reported as a dead flag and
  `retainCLIQueryParams` as a dead helper; both are generator output, untouched.
- Dogfood's reimplementation check reads JSON paths such as "dns.mx" and
  "asn.org" as hosts; the code uses "dns/mx" style paths for those two.
