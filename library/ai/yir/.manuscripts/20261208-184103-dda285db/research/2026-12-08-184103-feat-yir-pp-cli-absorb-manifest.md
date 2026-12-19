# Yir CLI Absorb Manifest

## Sources reviewed
- Yir Go SDK (github.com/yir-ai/sdk, `go/`): client methods for balance, single and batch quotes, submits (image, video, audio, music, 3D), job get / status long-poll / cancel / wait, multipart file upload, model contracts and model detail.
- Yir agent skill (github.com/yir-ai/skills, `skills/yir/scripts/yir.mjs`): `models`, `model`, `quote`, `image`/`video`/`audio`/`3d` (submit, poll, download with a JSON sidecar), `job`, `cancel`, `batch` (plan file, dry-run quote, budget cap).
- Yir gateway OpenAPI (github.com/yir-ai/docs, `openapi/gateway-openapi.json`): 21 operations; this is the generation spec.
- No third-party CLI or MCP server for the Yir gateway was found; the official SDK and skill are the only prior tools.

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Read wallet balance | Yir Go SDK GetBalance | (generated endpoint) balance | --json/--select, doctor uses it as the auth probe |
| 2 | Quote image/video/audio/3D job | Yir Go SDK QuoteImage/QuoteVideo/QuoteAudio/Quote3D; Yir skill `quote` | (generated endpoint) images quote, videos quote, audio quote, 3d quote | free, no job created; --dry-run shows the exact body |
| 3 | Batch quote up to 20 requests | Yir Go SDK QuoteBatch | (generated endpoint) quotes | one pricing snapshot, stdin JSON |
| 4 | Submit image/video/audio/3D job | Yir Go SDK SubmitImage/...; Yir skill `image`/`video`/`audio`/`3d` | (generated endpoint) images generate, videos generate, audio generate, 3d generate | Idempotency-Key handled, --max-cost passthrough |
| 5 | Get job / long-poll status / cancel | Yir Go SDK GetJob, GetJobStatusWithWait, CancelJob; Yir skill `job`/`cancel` | (generated endpoint) job get, job status, job cancel | typed exit codes, --select on nested result.files |
| 6 | Upload plan, complete, get file, download file | Yir Go SDK CreateFiles/CompleteFile/GetFile/GetFileContentURL | (generated endpoint) files create, files complete, files get, files content | raw endpoints for scripting |
| 7 | List model contracts / get one model with live prices | Yir Go SDK GetModelContracts/GetModel; Yir skill `models`/`model` | (generated endpoint) models list, models get | --select, local cache |
| 8 | Wait until a job is terminal | Yir Go SDK WaitJob/PollJob; Yir skill (polls after submit) | yir-pp-cli wait | uses the 30 s long-poll, exits non-zero on failed/cancelled |
| 9 | Upload a local file and get a file_ id | Yir Go SDK CreateAndUploadFile; Yir skill (uploads local references) | yir-pp-cli upload | multipart plan + PUT parts + complete in one command |
| 10 | Download result files before signed URLs expire | Yir skill (downloads to --out with a JSON sidecar) | yir-pp-cli download | names files by job, writes a sidecar with job id/model/charge |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Model shop | shop | hand-code | One `POST /v1/quotes` batch with the model swapped per entry, ranked by the live `expected_amount` next to the official estimate; no other tool ranks candidate models for one identical request (score 9/10) | Use this command to rank candidate models by live quote for one identical request. Do NOT use it to price different requests against one model; use 'quotes' instead. |
| 2 | One-shot run | run | hand-code | Composes quote -> submit with `max_cost` taken from the quote -> long-poll -> download, and records quote and job locally (score 9/10) | Use this command to take one request all the way to downloaded files. Do NOT use it to compare models first; use 'shop' instead. |
| 3 | Local ledger | ledger | hand-code | The gateway has no list-my-jobs endpoint; jobs written by `run`, `wait` and `download` are kept in local SQLite with quoted versus charged amount and the serving channel (score 8/10) | Use this command to list past jobs and their quoted-versus-charged amounts from the local store. Do NOT use it for jobs created outside this CLI; use 'job get <id>' instead. |

### Trimmed at Phase Gate 1.5 (operator decision)
- `batch` (8/10) and `rescue` (6/10) survived the brainstorm cut but were trimmed to keep this first print comparable in size to the other AI-generation CLIs in the library. `batch` needs a resumable state file and per-line idempotency keys; `rescue` is a small follow-up once `ledger` has real usage. Both are recorded as follow-up candidates, not stubs; nothing ships as a stub.

### Hand-code commitment
- 6 hand-written commands: `shop`, `run`, `ledger` (transcendence) and `wait`, `upload`, `download` (absorbed rows 8-10). 0 stubs.
- Expensive endpoints: every `* generations` call is billable. Live tests use quotes, reads, and only the cheapest image model.
