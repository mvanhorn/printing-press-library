# Yir CLI Brief

## API Identity
- Domain: Asynchronous media generation through a price-comparison router. One Yir API key submits image, video, audio (music, sound effects, speech) and 3D jobs; Yir picks a channel for each job (for example the model vendor's own API, fal, KIE, APIMart or WaveSpeed), bills the chosen channel's public price, and fails over to the next eligible channel when an attempt fails.
- Users: developers and agents that generate media in batches (landing pages, articles, product shots, short clips) and want one key and one job contract across many models and channels instead of one integration per provider.
- Data profile: jobs (id, status, model, parameters, result files with short-lived signed URLs, usage, billing, final_provider), quotes (supply, expected_amount, primary and official estimates), model contracts (operations, input modes, parameter rules, defaults), model detail with live per-channel prices, uploaded files, wallet balance.
- Homepage: https://yir.ai (brand site; the Gateway API is served from gateway.yir.ai and the docs from yir.ai/docs)
- Data sources: none (single-service CLI)

## Spec
- Source: the published gateway OpenAPI 3.1 document from the public docs repo (github.com/yir-ai/docs, `openapi/gateway-openapi.json`), title "Yir Standard Async AIGC API", 21 operations under `https://gateway.yir.ai/v1/*`.
- Auth: `Authorization: Bearer <YIR_API_KEY>` (gateway keys start with `yir_sk_`). Env var `YIR_API_KEY` is the convention used by the official SDK and agent skill.
- Submissions require an `Idempotency-Key` header; replaying the same key returns the same job instead of charging twice.
- `GET /v1/jobs/{id}/status?wait=N` long-polls up to 30 s and returns as soon as the status changes, so a wait loop does not need tight polling.
- `POST /v1/quotes` prices up to 20 requests against one pricing snapshot without creating jobs or charging anything.
- Files: `POST /v1/files` returns a multipart upload plan (signed part URLs), the client PUTs parts, then `POST /v1/files/{id}/complete`; the resulting `file_...` id is accepted wherever an input image, video or audio is accepted. `GET /v1/files/{id}/content` redirects (307) to a short-lived download URL.
- Error envelope: `{"error":{"code":"YIR_*","message":...}}` with stable codes (YIR_UNAUTHORIZED, YIR_INSUFFICIENT_BALANCE, YIR_NO_EXECUTABLE_ROUTE, YIR_INVALID_REQUEST, YIR_RATE_LIMITED, ...).

## Reachability Risk
- Low. The gateway is a documented public API behind plain Bearer auth; no browser clearance, no cookies. `GET /v1/balance` and `GET /v1/models` are safe authenticated probes.
- Cost risk, not reachability risk: every `generations` call is billable. Quotes are free. Live testing must stay on quotes, reads, and at most one or two of the cheapest jobs.

## Top Workflows
1. Quote, then generate one image with a budget cap: `quote image` -> `generate image --max-cost` -> wait -> download the files before the signed URLs expire.
2. Pick a model: list model contracts by type, read one model's parameters and its live per-channel prices.
3. Image or video from a local reference file: upload the file (multipart plan, PUT parts, complete) and pass the `file_` id as the reference.
4. Track and control jobs: get a job, long-poll its status, cancel it (no charge before provider submission).
5. Price several candidate requests side by side before committing (batch quote, up to 20 requests, one pricing snapshot).

## Table Stakes
- Every gateway operation as a typed command (balance, quotes x5, generations x5, quote batch, files x4, models x2, jobs x3).
- Agent-native output: `--json`, `--select`, `--dry-run`, typed exit codes, no prompts.
- Idempotent submits (auto-generated Idempotency-Key when the caller does not pass one).
- Wait until terminal and download results (the official SDK has WaitJob/PollJob; the agent skill downloads results with a JSON sidecar).

## Data Layer
- Primary entities: jobs (keyed by id, written whenever a job is created, fetched or awaited), model contracts.
- Sync cursor: none on the API side; there is no "list my jobs" endpoint on the gateway, so the local store is the only place a CLI user can list past jobs.
- FTS/search: job prompts/models in the local store; model ids and labels from the contract list.

## Codebase Intelligence
- Source: the official Go SDK (github.com/yir-ai/sdk/go). Auth: Bearer gateway key. Client methods mirror the REST surface (QuoteImage/Video/Audio/3D, QuoteBatch, SubmitImage/..., GetJob, GetJobStatusWithWait, CancelJob, CreateAndUploadFile, WaitJob, GetModel, GetModelContracts). Retries: idempotent submits retried with the same key; writes without a key are not retried.
- Rate limiting: per-key limits, 429 with Retry-After (`YIR_RATE_LIMITED`).

## Product Thesis
- Name: Yir CLI (`yir-pp-cli`)
- Why it should exist: Yir already gives one key across many image, video and audio models and channels; the CLI makes the safe sequence (quote, cap, submit, wait, download) one command for agents and shell scripts, and keeps a local record of jobs that the gateway does not list.

## Build Priorities
1. Full generated coverage of the 21 gateway operations with correct body/flag shapes and the Idempotency-Key header.
2. `wait` (long-poll to terminal) and `download` (save result files before the URLs expire).
3. `run`: quote -> submit with a max-cost cap derived from the quote -> wait -> download, in one command.
4. `upload`: local file -> multipart upload -> complete -> print the `file_` id.
5. `prices`: one model's live per-channel prices and the official reference, read from model detail.
