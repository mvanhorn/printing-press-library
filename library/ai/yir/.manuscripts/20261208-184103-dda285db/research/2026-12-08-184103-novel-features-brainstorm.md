## Customer model

**Persona 1: Mina, the landing-page producer**
- **Today (without this CLI):** Mina is a freelance front-end developer. For each client site she generates 10-30 hero images and a few short clips. She pastes prompts into curl or the Yir agent skill, copies job ids into a notes file and downloads results by hand. She cannot answer "which of the five candidate models is cheapest for this exact 1080p request right now?" without sending five separate quote calls and comparing the JSON herself.
- **Weekly ritual:** Every week she starts one or two client sites. She picks a model, quotes it, generates a batch of variants with a spend cap, waits, downloads and drops the files into the repo.
- **Frustration:** Comparing candidate models on price for the same request means hand-editing the request body once per model and eyeballing the results.

**Persona 2: Devon, the agent-pipeline engineer**
- **Today (without this CLI):** Devon runs a content pipeline in which an agent writes a JSONL file of 50-200 image or video requests per run. He loops over it in bash, hand-rolls Idempotency-Keys and sometimes double-submits after a crash and a re-run. He cannot answer "will this whole manifest fit in my balance and my budget before I submit anything?"
- **Weekly ritual:** Once a week he runs the nightly asset batch. He checks the balance, submits every line, waits for all the jobs and collects the files.
- **Frustration:** A crash halfway through a batch leaves him unsure which lines were submitted and charged. Re-running risks paying twice.

**Persona 3: Sofia, the cost-conscious solo founder**
- **Today (without this CLI):** Sofia generates product shots and promo clips for her own shop, a few jobs a day. The gateway has no "list my jobs" endpoint. She cannot answer "what did I spend this week, on which models, and which channel actually served each job?" She also loses result files because the signed URLs expire before she gets back to them.
- **Weekly ritual:** Every Friday she reviews what she generated and what it cost, and downloads the winners to her asset folder.
- **Frustration:** There is no history. Jobs she forgot to download are gone once the signed URLs expire, and she has no record of the charge or the final channel.

**Persona 4: Raj, the SDK-migrating backend dev**
- **Today (without this CLI):** Raj moves a fal-based service onto Yir. He scripts one-off requests to check that each model he used still works through the gateway, and what each would cost. He is careful about spend: he runs `quote` first, then submits with a hand-copied `max_cost`.
- **Weekly ritual:** He smoke-tests one more model per week. He quotes it, submits one cheap job, waits and checks `final_provider` and the charge against the quote.
- **Frustration:** He has to copy the quote's `expected_amount` into `--max-cost` by hand, and afterwards cannot see how the actual charge compared with the quote.

## Candidates (pre-cut)

| # | Name | Command | Description | Persona | Source | Long Description | Kill/keep check |
|---|------|---------|-------------|---------|--------|------------------|-----------------|
| 1 | Model shop | `shop` | Takes one request body plus a list of model ids, builds one `POST /v1/quotes` batch (max 20) with the model swapped per entry, and prints the results ranked by `expected_amount` with the official estimate alongside. | Mina, Raj | (a), (b) | Use this command to rank candidate models by live quote for one identical request. Do NOT use it to price different requests against one model; use 'quotes quote-batch' instead. | Passes: live quote only, no hard-coded prices. |
| 2 | One-shot run | `run` | Quote, then submit with `max_cost` derived from the quote, wait, download. Stores the quote and the job locally. | Mina, Raj | (b) | Use this command to take one request all the way to downloaded files. Do NOT use it for a file of many requests; use 'batch' instead. | Passes: composes four endpoints. |
| 3 | Manifest batch | `batch` | Reads a JSONL manifest and runs one batch quote. It checks the total against `GET /v1/balance` and an optional `--budget`. It then submits each line with an Idempotency-Key derived from a hash of the line, waits for all jobs and downloads the files. | Devon | (a), (b) | Use this command to run many requests from a JSONL file with safe re-runs. Do NOT use it for a single request; use 'run' instead. | Passes if descoped to sequential submit with a bounded wait loop. |
| 4 | Local ledger | `ledger` | Lists locally recorded jobs (written by `run`, `batch`, `wait` and `download`) with status, model, `final_provider`, quoted amount, charged amount and download state. Filters: `--since`, `--status`, `--model`. | Sofia | (c) | Use this command to list past jobs and their quoted-versus-charged amounts from the local store. Do NOT use it for aggregate totals; use 'analytics --group-by' instead. | Passes: local SQLite. |
| 5 | Rescue downloads | `rescue` | For locally known succeeded jobs not yet downloaded, re-fetches each job with `GET /v1/jobs/{id}` to get fresh signed URLs and downloads the files. | Sofia, Mina | (b), (c) | Use this command to recover files for known jobs that were never downloaded. Do NOT use it for a job you just submitted; use 'download' instead. | Passes: live job fetch plus local state. |
| 6 | Prices view | `prices` | Prints one model's per-channel prices and availability from `GET /v1/models/{creator}/{model}`. | Mina | (b) | none | Fails reimplementation and wrapper check. |
| 7 | Spend rollup | `spend` | Sums charged amounts by model, provider and day from local jobs. | Sofia | (c) | none | Duplicates the framework `analytics --group-by`. |
| 8 | Quote-vs-charge variance | `variance` | Joins the stored quote with the final job billing and reports the difference. | Raj | (c) | none | Passes, but better as columns in `ledger`. |
| 9 | Parameter finder | `fits` | Filters model contracts (`?include=parameters`) to models that support given parameters, such as a 10 s duration or image-to-video. | Mina | (a) | none | Verifiability low: depends on the contract schema's parameter rule shapes. |
| 10 | In-flight watcher | `watch` | Polls all non-terminal local jobs continuously. | Devon | (c) | none | Fails scope: persistent background process. |
| 11 | Failover report | `failover` | Lists jobs whose `final_provider` differs from the primary quoted channel. | Raj | (c) | none | Duplicates `analytics --group-by final_provider` and needs primary channel stored. |
| 12 | Affordability check | `afford` | Compares the sum of a batch quote against the wallet balance. | Devon | (a) | none | Passes, but too thin to stand alone; folded into `batch`. |

## Survivors and kills

### Survivors

| # | Feature | Command | Score | Persona served | Buildability | How It Works | Data source | Evidence | Long Description |
|---|---------|---------|-------|----------------|--------------|--------------|-------------|----------|------------------|
| 1 | Model shop | `shop` | 9/10 | Mina, Raj | hand-code | Builds one `POST /v1/quotes` batch from one request body with the model id swapped across up to 20 candidates, then ranks by the returned `expected_amount` and shows the official estimate, using no external dependencies and no hard-coded prices. | `// pp:data-source live` | Brief Top Workflow 5 (side-by-side batch quote) and Workflow 2 (pick a model); the Yir skill has no cross-model ranking. | Use this command to rank candidate models by live quote for one identical request. Do NOT use it to price different requests against one model; use 'quotes quote-batch' instead. |
| 2 | One-shot run | `run` | 9/10 | Mina, Raj | hand-code | Calls the quote endpoint, submits to the generations endpoint with `max_cost` set from the quote's `expected_amount`, long-polls `GET /v1/jobs/{id}/status`, then downloads `result.files` and records the quote and job locally. | `// pp:data-source live` (writes local store) | Brief Top Workflow 1 and Build Priority 3; the SDK and skill expose the steps separately. | Use this command to take one request all the way to downloaded files. Do NOT use it for a file of many requests; use 'batch' instead. |
| 3 | Manifest batch | `batch` | 8/10 | Devon | hand-code | Reads JSONL requests, runs one `POST /v1/quotes`, checks the total against `GET /v1/balance` and `--budget`, then submits each line with an Idempotency-Key derived from the line hash so a re-run returns the same jobs, and waits and downloads, using only gateway endpoints. | `// pp:data-source live` (writes local store) | Brief users (batch generators for pages and articles), Top Workflow 5, and the idempotency-key replay behavior documented in the spec. | Use this command to run many requests from a JSONL file with safe re-runs. Do NOT use it for a single request; use 'run' instead. |
| 4 | Local ledger | `ledger` | 8/10 | Sofia, Raj | hand-code | Reads the local SQLite jobs table written by `run`, `batch`, `wait` and `download`, and prints status, model, `final_provider`, quoted amount, charged amount and download state with `--since`, `--status` and `--model` filters, using no network calls. | `// pp:data-source local` | Brief Data Layer: "there is no list-my-jobs endpoint, so the local store is the only place a CLI user can list past jobs." | Use this command to list past jobs and their quoted-versus-charged amounts from the local store. Do NOT use it for aggregate totals; use 'analytics --group-by' instead. |
| 5 | Rescue downloads | `rescue` | 6/10 | Sofia, Mina | hand-code | Selects locally recorded succeeded jobs with no downloaded files, re-fetches each with `GET /v1/jobs/{id}` for fresh signed URLs and saves the files, using no external dependencies. | `// pp:data-source auto` | Brief: result URLs are short-lived and the gateway cannot list jobs; Top Workflow 1 requires downloading before expiry. | Use this command to recover files for known jobs that were never downloaded. Do NOT use it for a job you just submitted; use 'download' instead. |

Survivor checks (all answered per candidate):
1. Weekly use: `shop` and `run` are used each time a model or request is chosen; `batch` is the weekly nightly asset run; `ledger` is the Friday review; `rescue` runs after any session that left jobs undownloaded.
2. Wrapper vs leverage: none is a rename of one endpoint. `shop` builds a batch from a swap and ranks it; `run` and `batch` compose four or more calls; `ledger` and `rescue` depend on the local store.
3. Transcendence proof: `shop` is service-specific cross-call composition; `run` and `batch` are cross-call composition; `ledger` is local SQLite; `rescue` is local SQLite plus live refresh.
4. Sibling kill: `shop` beat `prices` (a single-model view of absorbed #7); `run` beat `afford` (a pre-check that does not stand alone); `batch` beat `watch` (needs a background process); `ledger` absorbed `variance` as its quoted-versus-charged columns; `rescue` beat `spend` (an aggregate of the same store that `analytics` already covers).
5. Buildability: all five are `hand-code`, about 50-150 lines of Go each, using the generated client and store.
6. Long-description validity: each description references only surviving commands (`quotes quote-batch` and `analytics` are generated or framework commands).

### Killed candidates

| Feature | Kill reason | Closest surviving sibling |
|---------|-------------|---------------------------|
| `prices` | A thin formatting of the absorbed `models get-model` call, so it fails the wrapper check. | `shop` |
| `spend` | Duplicates the framework `analytics --group-by` over the same local store. | `ledger` |
| `variance` | Too small to stand alone; folded in as quoted-versus-charged columns in `ledger`. | `ledger` |
| `fits` | Low verifiability: depends on the contract schema's parameter rule shapes. | `shop` |
| `watch` | Needs a persistent background process, which fails the scope check. | `batch` |
| `failover` | Duplicates `analytics --group-by final_provider` and would need the primary channel stored. | `ledger` |
| `afford` | Too thin to stand alone; folded into `batch`'s balance pre-check. | `batch` |
