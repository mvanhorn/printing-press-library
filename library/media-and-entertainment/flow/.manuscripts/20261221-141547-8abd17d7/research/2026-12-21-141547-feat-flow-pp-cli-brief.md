# Google Flow CLI Brief (reprint research, 2026-12-21)

> Supersedes `manuscripts/flow/20260829-151601-99f635ea/research/2026-08-29-151601-feat-flow-pp-cli-brief.md`.
> The prior brief's "User Vision" section (audio-drama pipeline, Scribe recap scripts, Drive episode folders, mp3 mux-back) belonged to the original printer's workflow. The current user gave no vision, so it is **not carried** here. Those 7 novel features remain available as reprint input in the prior absorb manifest; Phase 1.5 should re-score them against general Flow power users and keep only the ones that generalize.

## Changes since 2026-08-29 research

These change scope. Read them before reusing anything from the prior spec.

1. **The host moved, and the prior auth model no longer works.** `https://labs.google/fx/tools/flow` now answers **308 → `https://flow.google.com/`** (checked directly 2026-12-21). `https://labs.google/fx/api/auth/session`, the NextAuth route that handed out the `ya29.` access token, answers **410 Gone** (checked directly 2026-12-21; gflow-cli first saw it 2026-10-22, issue #1023). The new frontend is an Angular "boq" app (`bl=boq_labs-ai-sandbox-frontend_20261216.12_p0` in today's shell). It sends **no `Authorization: Bearer` header** and **never calls `aisandbox-pa.googleapis.com`** (gflow-cli spike 2026-11-09, PR #1205). The prior spec had `base_url: https://aisandbox-pa.googleapis.com/v1`, tRPC on `labs.google/fx/api/trpc`, and auth `FLOW_SESSION_TOKEN` (ya29) plus the NextAuth cookie. **All of that is dead for migrated accounts. Do not reuse it.**
2. **New wire protocol: Google `batchexecute` with cookies.** Every call is `POST https://flow.google.com/_/AiSandboxAngularFrontend/data/batchexecute?rpcids=<id>&source-path=…&f.sid=…&bl=…&hl=…&rt=c&_reqid=…`. The body is `f.req=<url-encoded JSON>&at=<CSRF>`, and the request carries the header `x-same-domain: 1` plus the Google cookies. Replies use the `)]}'` envelope with `wrb.fr` frames. Reads work from plain HTTP with no browser.
3. **reCAPTCHA status has partly changed.** Generation submits still carry a single-use reCAPTCHA Enterprise token: it lives about 2 minutes, only `grecaptcha.enterprise.execute()` in a live page can mint it, and it is embedded in the `f.req` payload. gflow-cli now shows that a **headless** Chrome can mint the token, after which the submit goes over **direct HTTP**. The spike measured 30/30 images and 6/6 videos per mode on 2 accounts, and this has been gflow's default since v0.108.0 (late Nov 2026). Generation can therefore be automated with a headless browser used only as a token minter. It still cannot be done with **no browser at all**. Printing Press's rule against a resident hidden browser as shipped transport still applies, so the scope decision is the same as before (prepare and hand off), but the reason is now policy, not technical impossibility.
4. **Models changed.** Veo 3.1 Fast and Veo 3.1 Quality are **no longer listed** on Flow's models and credits help pages. Today Flow offers **Omni Flash 1.2** (3–15 s, 360p/720p, edit, extend, upscale) and **Veo 3.1 Lite** (4/6/8 s, 720p). Omni 1.1 Flash was retired on 2026-12-07 (gflow-cli CHANGELOG). The image models are Nano Banana 3 (new 2026-12-08, native 1K/2K, up to 14 reference images, 8K upscale), Nano Banana 2.1, and Nano Banana 2 Lite. **Nano Banana Pro retires 2026-12-22**, tomorrow. Model lists must be read live (rpc `HTrJv`), not hardcoded.
5. **Pricing changed.** Flow credits now come in tiers: free accounts get 50/day; on top of that, Plus gets +200/month, Pro +1,000, Ultra $100 +10,000, and Ultra $200 +25,000. Omni costs are per second (360p 1 credit/s, 720p 3 credits/s; 2× per second for seconds 11–15). Veo 3.1 Lite costs 10 credits per generation, 5 on Ultra, and 0 in Ultra-20x "Lower Priority" mode. Upscale to 1080p is free for clips up to 10 s; 4K is 50 credits flat and Ultra only. Images spend no credits but draw on a daily image quota.
6. **New product surfaces.** A redesigned **Flow agent** (2026-12-15, early access, Ultra, desktop web) plans, generates, scores and edits multi-shot videos up to 60 s, with narration, Lyria soundtrack, motion graphics and resize to 16:9, 9:16 or 1:1. There is also a new "agent-centric composer" layout. Earlier in 2026 came **Flow Tools** (custom natural-language tools, I/O May 2026), mobile apps, **Characters** (face, body and voice bundles mentioned as `@Name`), custom voices, natural-language **asset search**, **collections** (nestable), **Download project**, Video-to-Video editing, image **layers** and **layered SVG** export, and a Workspace rollout (2026-01-14).
7. **An official API now covers model-level generation, though not Flow itself.** The Gemini API shut down the Veo 3.1 *preview* IDs on **2026-10-22** and points users to **`gemini-omni-1.2-flash`**. That model handles text, image and video in and video with native audio out, plus edit via the Interactions API, extend, and up to 4K. GA Veo 3.1 is on Vertex / "Gemini Enterprise Agent Platform". So the same *models* can be reached from an official, documented, API-key path billed per call. Flow's *product state* (projects, assets, characters, collections, scenes, credits ledger, agent) has **no official API**, and there is still no official Flow export API.
8. **The prior art is far ahead of where it was.** `ffroliva/gflow-cli` now has 2,452★, 310 forks and release v0.121.0 (2026-12-20). It offers 70+ commands, 39 MCP tools, an OpenAI-compatible image endpoint and a local catalog. At least 10 other Flow MCP servers have appeared since August.

## API Identity
- **Domain:** Google Flow is Google Labs' AI filmmaking studio. It generates video with Gemini Omni Flash 1.2 and Veo 3.1 Lite and images with Nano Banana 3, 2.1 and 2 Lite, and organizes work as projects holding assets, characters, scenes and collections, with a credit-metered generation pipeline and a chat agent. Since roughly Sep–Oct 2026 it is served at `flow.google.com`, and `labs.google/fx/tools/flow` now 308-redirects there. The private API is `batchexecute` RPCs on `flow.google.com/_/AiSandboxAngularFrontend/data/batchexecute`. Generated media is served from signed URLs on `flow-content.google`.
- **Users:**
  - Google AI Plus, Pro and Ultra subscribers.
  - Free users on 50 credits a day, who cannot generate video during peak hours, roughly 14:00–17:00 UTC.
  - Workspace customers, since Jan 2026.
  - Creators making short-form video, ads, explainers and character-consistent series.
  - A large automation crowd: many Chrome extensions on the Web Store for bulk prompts and auto-download (FlowForge Pro, Auto Flow Generator, AutoKuak, RenderMotif and others), plus paid relays such as useapi.net and openflowmcp.com.
- **Data profile:** All data is user-owned and private. Projects hold media: images, videos, uploads, characters, scenes and collections. Each media item has a workflow id, media id, prompt, model key, status (`6` submitted, `2` running, `3` done), aspect, size and signed URLs. Alongside that sit the credits balance and activity, the model catalog with retirement dates, and agent chat sessions. Generation is credit-metered; reads are free.
- **Homepage:** https://flow.google.com/. Evidence: `curl https://labs.google/fx/tools/flow` returns `308 → https://flow.google.com/`. The blog post of 2026-12-15 says "early access … on desktop web at flow.google.com", and the help center is https://support.google.com/flow.
- **Data sources:** none (single-service CLI). An optional secondary is the official Gemini API (`gemini-omni-1.2-flash`, key-based) for BYO-key generation. That is a separate billing model; see Product Thesis.

## Reachability Risk
- **Overall: Medium.** The read surface is Low risk; generation is High risk.
- **Read surface (Low):** Plain HTTPS from a cookie jar, with no browser and no reCAPTCHA. Evidence is gflow-cli's 2026-11-09 spike (#1192 / PR #1205) and its shipped `flow_wire` module (#1229, #1799):
  - Requests send the Google cookies plus `at` (`SNlM0e`), `f.sid` (`FdrFJe`) and `bl` (`cfb2h`), all scraped from one cookie-carrying GET of `https://flow.google.com/`.
  - Return codes: 200 with cookies and `at`, **400** with a junk `at`, **401** with no cookies.
  - A shell without `SNlM0e` is the signed-out shell, so treat it as an auth failure.
  - **Minimal cookie set** (one-pass elimination, N=1): `OSID` (host flow.google.com), plus `SID`, `__Secure-1PSIDTS` and `__Secure-3PSID` (.google.com). Without `OSID` the server sends 302 to accounts.google.com.
  - The server rotates `*SIDCC` on every read. `*PSIDTS` and `*PSIDRTS` rotate only while a browser runs, so how long a disk-exported jar keeps working is **unmeasured**.
  - ByteLandTechnology/flow-mcp mentions **DBSC** (Device Bound Session Credentials) during sign-in. If Google binds `*PSIDTS` to the device, exported cookies may die quickly. This is **unverified** and must be tested in Phase 5.
- **Generation surface (High):** The payload carries a reCAPTCHA Enterprise token, `["<~2448-char token>",1]` inside `f.req`. A pure-HTTP submit without a page-minted token is refused. A fresh token minted headless in Chrome is accepted (gflow #1371 spike: GO). Separately, Google's WAF returns `PUBLIC_ERROR_UNUSUAL_ACTIVITY` (HTTP 200 with an error frame, or gRPC 7) on volume:
  - About 90 images a day on one profile caused late-day refusals.
  - A burst of 14 submits in about 90 s opened a refusal window.
  - A refused page stayed refused for 20 minutes.
- **gflow-cli issue counts** (`gh search issues --repo ffroliva/gflow-cli`, 2026-12-21; total / open):
  - `flow.google.com`: 200+ / 26 (host migration: #639, open since 2026-09-02)
  - `reCAPTCHA`: 43 / 9
  - `blocked`: 55 / 6
  - `broken`: 47 / 6
  - `401`: 29 / 4
  - `unusual activity`: 17 / 4
  - `deprecated`: 23 / 3
  - `403`: 13 / 0
  - `rate limit`: 7 / 2

  The repo has 81 open issues overall. Notable ones:
  - #906 (open since 2026-09-27): Flow refuses Playwright-driven submits with an "unusual activity" card while manual Chrome works. A commenter a month later: "Some profiles get hit and others don't. Proxies, different plans and anti-detect browsers didn't help."
  - #1912 (open): `p0UkFb` upscale refusals on one account persisted all day.
  - #1023 (closed): labs session URL 410.
- **Community lockouts** (discuss.ai.google.dev, 2026):
  - "Flow API Queue Deadlock & Persistent 403 Unusual Activity Lockout" (/t/173304)
  - "Account Flagged for 'Unusual Activity' – Pro Subscriber Lockout" (/t/198249)
  - "Sticky project usage security throttles" (/t/174337)
  - An account temporarily suspended on 2026-07-09 after a third-party automation tool, restored on appeal the next day (reported in the thread set).
  - gflow's ACCOUNT_SAFETY doc: "We have never observed an account ban", but WAF and profile scoring are real.
- **Throttle semantics:** HTTP 429, or an in-band gRPC code 8 (resource exhausted), is rate limiting. Honor `Retry-After` (gflow caps it at 60 s). Treat gRPC 13 and 14 as transient.
- **Probe-safe endpoint:** `POST batchexecute?rpcids=nzlxg` with `f.req=[[["nzlxg","[]",null,"generic"]]]` (credits). It is read-only and free. A junk `at` gives 400, so it doubles as an auth probe.
- **Platform caveat:** gflow keeps direct cookie reads **off by default on macOS**, because reading Chrome's cookie DB triggers a Keychain prompt. A Go CLI that imports cookies (for example the user pastes them, or a `--cookies-file`) avoids that path.

## Top Workflows
1. **Check credits before spending**, and see what a planned batch will cost. Credits are now per second for Omni, with different prices by tier and resolution, so users need the balance (`nzlxg`) plus a cost estimate from the live model catalog (`HTrJv`).
2. **Sync, browse and search my projects and media offline**, then bulk-download finished clips and images at a chosen resolution. Inputs: `UpteDb` (project list, 100 per page), `Zzl0ze` (per-project listing including queue and status), and `as29s` (record plus signed mp4/poster URL by workflow id). Downloads use the signed `flow-content.google` URL; these are bearer URLs that expire in about 6 h, so never log them. The web UI's "Download project" is one project at a time, and bulk download is the top reason for the many Chrome extensions.
3. **Watch in-flight generations and reconcile failures.** Poll `jwpduf` or `as29s` by workflow id until status `3`, and detect failures. This answers "did my 99%-stuck job finish, and was I charged?". The top forum complaint is credits deducted for failed or stuck generations, and an auditable local ledger of submissions against status against credit deltas directly addresses it.
4. **Batch prompt queue with prepare and hand-off.** Build a versioned queue of shots (prompt, model, aspect, duration, frames or ingredients, `@Character`), estimate its cost, and hand each item to the user's real browser (or a headed, user-visible session) to submit. Then auto-collect the results by watching the project listing. This is the most-requested automation, but it is reCAPTCHA-gated.
5. **Housekeeping.** Trash or restore media (`pGCYOe`) and create projects (`jHPbke`). Both are writes that need **no** reCAPTCHA token (gflow `flow_wire` allow-list). Characters and collections are UI-driven today: their wire is unmeasured on flow.google.com.

## Table Stakes
Drawn from gflow-cli, which is the bar, plus the MCP crowd:
- Auth login and status, with a clear signed-out diagnosis and typed exit codes (gflow: auth 401 envelope, exit 10 for WAF, 4 for rate limit, 37 for zero balance, `charged: yes/no/maybe` and `next_action: retry/wait/reconcile` on every error).
- `credits` (balance), and `models list` with credit prices and retirement dates.
- `project list/create/rename`, plus `media list/get/trash/restore` and download with the upscale tiers (270p GIF, 720p original, 1080p, 4K).
- Generation: text-to-video, image-to-video (first frame, or first and last), reference/ingredients-to-video, extend, edit, and text-to-image or image-to-image at counts 1–4 with 14 aspects. gflow does these; we would only **prepare** them.
- Character create and `@Name` mention, multi-scene manifests (`movie run`), JSON batch with dependencies, and local ffmpeg assemble and captions.
- A local media catalog (gflow `data sync` / `data list`).
- An MCP server with a **`--no-spend`** mode that never registers credit-spending tools.
- `--json` everywhere, `--help --json` tree, `doctor`.

## Data Layer
- **Primary entities:**
  - `project` (id, title, created)
  - `media` (media_id, workflow_id, project_id, kind image/video/upload, prompt, model key such as `abra_t2v_8s`, aspect, duration, status, size_bytes, created, caption/title, collection, trashed)
  - `character` (entity id, name, images, voice)
  - `collection`
  - `credit_snapshot` (ts, balance, tier)
  - `model` (family, key, credit price, retires_on)
  - `queue_item` (local only: prompt spec, estimated cost, handed-off ts, matched workflow_id)
- **Sync cursor:**
  - `UpteDb` pages projects 100 at a time; the page-token slot in the reply is to be confirmed in Phase 1.7.
  - `Zzl0ze` takes `["projects/<project_id>",null,null,null,[1]]` and returns the full project listing, including queued items (gflow spike 2026-09-08 "migrated queue is readable on Zzl0ze"); whether it paginates for large projects is **unverified**.
  - Incremental sync is by project, with a per-media `status != 3` re-poll set.
  - Credits must **never be cached**: always read live before any billed decision (gflow's rule, and a sound one).
- **FTS/search:** SQLite FTS5 over prompt, caption/title, project title and character name. Flow's own search is semantic and online-only. Ours is offline, scriptable and cross-project, which the web UI cannot do: its search is per-project.

## Codebase Intelligence
- **Source:** direct read of `ffroliva/gflow-cli` (`README.md`, `docs/DIRECT_TRANSPORT.md`, `docs/ARCHITECTURE.md`, `docs/ACCOUNT_SAFETY.md`, `docs/superpowers/spikes/*`, CHANGELOG), as of v0.121.0 on 2026-12-20. This is not DeepWiki.
- **Auth:**
  - Google SSO cookies plus the flow.google.com `OSID`.
  - The CSRF token `at` comes from `WIZ_global_data.SNlM0e` in the HTML shell, alongside `FdrFJe` (`f.sid`) and `cfb2h` (`bl`). Refresh is one cookie GET, with no OAuth.
  - Proposed env vars for the generator:
    - `FLOW_COOKIES`: a cookie header string or a Netscape cookies.txt path, carrying at least `SID`, `__Secure-1PSIDTS`, `__Secure-3PSID` and `OSID`.
    - Optional `FLOW_AT`: a pre-scraped `at`, otherwise auto-scraped.
    - Retire `FLOW_SESSION_TOKEN`, since no ya29 is obtainable.
- **RPC map** (rpcid: purpose; ✓ means measured page-free by gflow):

  | rpcid | Purpose | Page-free? | Notes |
  |---|---|---|---|
  | `nzlxg` | credits balance, arg `[]` | ✓ | |
  | `HTrJv` | model catalog with families and retirement dates | ✓ | |
  | `UpteDb` | project list | ✓ | 100 per page |
  | `Zzl0ze` | project listing, media and queue | ✓ | |
  | `as29s` | generation record plus signed URLs, by workflow id | ✓ | |
  | `jwpduf` | status poll | | The app polls every 5.00 s. |
  | `QZasKb` | 270p GIF | ✓ | No token needed. |
  | `pGCYOe` | trash / restore | ✓ | Write, no token. |
  | `jHPbke` | project create | ✓ | Write, no token; gflow keeps it opt-in. |
  | `o8DA4` | project rename | | |
  | `o30O0e` | account / email | | Signed-in oracle. |
  | `WuwhI` | prompt history save | | |
  | `maseQ` | upload | | |
  | `ogiZ0b` | image generate | | reCAPTCHA. |
  | `YhhmEf`, `eb1hJf`, `MZZa6b`, `nprQif` | video generate | | reCAPTCHA. |
  | `p0UkFb` | video upscale/export | | reCAPTCHA. |
  | `SPrCad` | image upscale | | reCAPTCHA; cookie-only gets `PUBLIC_ERROR_UNUSUAL_ACTIVITY`. |
  | `b7qELb` | image layers | | reCAPTCHA. |
  | `NY6MHc` | layered SVG | | reCAPTCHA. |
  | `jIps6` | video edit | | reCAPTCHA. |
  | `bOKtO`, `iFxMud` | agent-centric composer | | |

- **Data model:** the record shared by `YhhmEf`, `jwpduf` and `as29s` is `[workflow_id, project_id, media_id, "CAE", null, [[ts], prompt, …, [STATUS], 1, poster_url, [], null, mp4_bytes], null, [[…, video_url@[0][8], …, model_key@[0][12], …], [null,null,[duration]], [workflow_id]]]`. Download the mp4 from `MEDIA_INFO[0][8]`, not from the poster URL, and verify the `ftyp` box.
- **Rate limiting:**
  - At most 4 concurrent submits per profile.
  - More than 8 submits in 120 s is flagged.
  - Treat a 429 or in-band code 8 as a throttle window: honor `Retry-After`, capped at 60 s.
  - Reads share Flow's throttle window with the page.
  - A refusal is retried at most once, from a fresh browser.
- **Architecture insight:** "browser to submit, `batchexecute` over HTTP to observe." That split fits Printing Press exactly: ship the observe and housekeeping half as pure Go HTTP. The submit half is either an explicit hand-off, or (if the user opts in) delegation to an external tool such as gflow, rather than a hidden resident browser.

## Product Thesis
- **Name:** `flow-pp-cli` (display name: "Google Flow").
- **Why it should exist:** gflow-cli is excellent at *generating*, but it is a 70-command Python + Playwright + Chrome stack. Every read either needs Chrome or is disabled by default on macOS. It also treats the local catalog as a side effect of generation. `flow-pp-cli` is the opposite: a single static Go binary that needs no browser, Python or Chrome at runtime, and is a **read-and-ledger-first** companion to Flow:
  - an instant offline mirror of every project and asset, with cross-project FTS (Flow's own search is per-project and online);
  - bulk download at a chosen upscale tier;
  - a live credits and cost estimator driven by the real model catalog, which handles the per-second Omni pricing and model retirements;
  - generation watch and reconcile, with a "was I charged for that failure?" ledger;
  - safe no-token housekeeping (trash, restore, create project);
  - an MCP surface that is **read-only and free by default**.
- **Generation:** the CLI builds and costs a versioned shot queue, then hands each item off to the user's browser at the right project and composer state. It then auto-collects the results by diffing the project listing. This is honest about the reCAPTCHA gate and never runs a hidden resident browser.
- **Optional:** a BYO `GEMINI_API_KEY` path to the **official** `gemini-omni-1.2-flash` API for headless generation, clearly labeled as separate pay-per-call billing that does not draw on Flow credits. This is the only fully headless generation path that does not breach ToS. Its outputs are not Flow project assets.

## Build Priorities
1. **Auth and session over batchexecute.** Use a cookie import (`FLOW_COOKIES` / `--cookies-file`, or the browser-cookie import the generator supports), scrape the shell for `at`, `f.sid` and `bl`, build and decode the `batchexecute` envelope (`)]}'`, `wrb.fr`), and use `nzlxg` as the auth probe. `doctor` should report a signed-out shell, cookie age and the build label. **Phase 1.7 must re-sniff on flow.google.com.** The prior HAR and spec (aisandbox-pa and tRPC) are obsolete.
2. **Read data layer and sync.** Cover `UpteDb`, `Zzl0ze`, `as29s` and `HTrJv`, writing into SQLite with FTS. Commands: `projects`, `media list/get/search`, `credits`, `models`, `sync`.
3. **Download and watch.** Download from signed URLs with resolution tiers (720p original, GIF), poll `as29s`/`jwpduf` until done, and keep a reconcile ledger of submissions, status and credit deltas.
4. **Cost estimation and queue.** A versioned shot-queue file with `queue estimate` (live catalog and prices) and `queue handoff` (open the browser at the project). After the user submits, `queue collect` matches new media to queue items.
5. **No-token writes.** Trash, restore and project create via `pGCYOe`/`jHPbke`, behind `--dry-run` and explicit confirmation.
6. **MCP enrichment** (applied per the user's choice). Add intent tools ("what will this batch cost", "sync and find clips matching X", "download everything finished today") and annotate every tool read-only or no-spend.
7. **Auth enrichment** (applied). Canonical env vars `FLOW_COOKIES` (and optionally `FLOW_AT`); remove `FLOW_SESSION_TOKEN`; `auth login --cookies-file`; a clear 401/400 diagnosis.

### Competitor / prior-art table

| Repo / package | What it does | Transport | Activity |
|---|---|---|---|
| ffroliva/gflow-cli (PyPI `gflow-cli`) | Full CLI plus MCP (39 tools): t2v/i2v/r2v, extend, edit, upscale, characters, movie manifests, batch, catalog, OpenAI-compatible image API | Python. Headless Chrome mints reCAPTCHA, then **direct batchexecute HTTP** for measured shapes; headed Playwright UI automation otherwise; cookie-only HTTP for reads (off by default on macOS) | 2,452★, 310 forks, v0.121.0 on 2026-12-20, commits on 2026-12-21, 81 open issues |
| ffroliva/gflow-studio | Tauri desktop client on top of gflow | Same as gflow | 4★, pushed 2026-10-26 |
| abdureda1999-ai/google-flow-mcp | MCP: Flow video/image with your account; Gemini API fallback with a key | Hidden real-Chrome profile automating the UI (Python/uv); optional official Gemini API | 100★, pushed 2026-11-29 |
| miyakejima/google-flow-mcp | MCP for Codex, Antigravity and others: generate and download | "Flow Login Bridge" Chrome extension sends Google cookies to a 127.0.0.1 bridge, plus Playwright/CDP | 55★, pushed 2026-11-29 |
| Mitanshp5/Google-Flow_MCP | Cross-platform MCP | Playwright `connectOverCDP` to the user's Chrome; passively observes batchexecute (`ogiZ0b`, `eb1hJf`, `YhhmEf`, `nprQif`, `MZZa6b`) | 27★, pushed 2026-12-06 |
| RohaanA/google-flow-mcp | Characters, Veo/Omni, scenes | Playwright over CDP (`FLOW_CDP_URL`) | 21★, pushed 2026-09-27 |
| ParkSangGwon/google-flow-mcp | Video and image, Scene Builder | Chrome launched outside Playwright, attached over CDP | 19★, pushed 2026-12-07 |
| roshanarnav25-sloth/google-flow-mcp | MCP with a credit cap | **labs.google tRPC** (likely broken by the host move; unverified) | 19★, pushed 2026-10-24 |
| ByteLandTechnology/flow-mcp | Rust/Node MCP: generate, characters, edits, scenes, agent chat | Persistent Chrome over CDP, visible window ("Flow can reject generations from headless Chrome"); handles DBSC at sign-in | 9★, pushed 2026-12-21 |
| GabrielGargiuloDev/google-flow-mcp | Image and video via an AI Pro subscription | Browser automation | 23★, pushed 2026-07-03 (stale) |
| felipedamacenoteodoro/mcp-google-flow | Agents controlling Flow from your browser | Browser extension | 8★, pushed 2026-10-08 |
| molkex/mcp-flow-google (openflowmcp.com) | Hosted MCP | **Hosted SaaS** holding the user's Google tokens (AES-GCM); $6/month and up | 10★, pushed 2026-12-20 |
| useapi/google-flow-api (useapi.net) | Paid third-party REST and MCP for Flow: videos, images, agent chat, characters, voices | **Hosted relay** on the user's connected Google account; $15/month | 133★, pushed 2026-12-19 |
| duckmartians/G-Labs-Studio | Desktop batch generator, multi-account | Account and token pool (Vietnamese UI) | 38★, pushed 2026-12-19 |
| daodeqing/cpa-plugin-GFlow | Flow account-pool plugin for an API proxy | Account pool | 7★ |
| `@lechcher/gflow-cli` (npm/jsr) | Node CLI: images, video, Flow Music | Logged-in Chrome | Not measured |
| PyPI `google-flow`, `veotools`, `veo-mcp-server`, `mcp-veo3` | Image-only Flow wrapper / official GenAI SDK Veo wrappers | Mixed; the Veo ones use the **official API** | Not measured |
| Chrome Web Store: FlowForge Pro, Auto Flow Generator, Flow AutoKuak, RenderMotif, KoseFlow, AutoFlow, GoogleFlow Batch | Bulk prompting and auto-download | In-page extensions | Many listings; shows demand for batch and bulk download |

No competitor offers a browserless, single-binary, offline-searchable, ledger-first Flow companion. That is the gap.

### User pain points (concrete)
1. **Credits charged for failed or stuck generations, with no audit trail.**
   - "Glitch causing generation to fail, credits permanently deducted; support refuses to escalate" (discuss.ai.google.dev /t/179628)
   - "Ultra subscriber Agent Mode batch generation failing … 5 days, credits deducted, zero output" (/t/173355)
   - "Flow Video Generation Fails at 99% Since Thursday" (/t/173721)
   - "Flow Omni Flash Pass-Through Bug – Requesting ~500 Credit Refund" (/t/173729)
2. **Opaque "unusual activity" lockouts and throttles**, often after rapid or batch use, with no visible state. Threads: /t/173304, /t/198249, /t/174337, /t/171191; "Ultra (20x) account locked out with 'Come back tomorrow'" (/t/188404).
3. **No bulk download or export, and no cross-project view.** Help says "Download project" works one project at a time from the More menu. There is no documented Takeout coverage; the privacy page offers export by email to `ai-test-kitchen-data-export@google.com`. The demand shows in a dozen Chrome extensions whose headline features are batch prompting and auto-download. Also: ~800 credits expired unused (/t/187021). Monthly credits don't roll over, which makes a balance and refresh-date view valuable.

## Sources
- https://flow.google.com/ (fetched 2026-12-21; shell `bl=boq_labs-ai-sandbox-frontend_20261216.12_p0`)
- `curl https://labs.google/fx/tools/flow` → 308 to flow.google.com; `curl https://labs.google/fx/api/auth/session` → 410 (2026-12-21)
- https://support.google.com/flow/answer/16526234?hl=en (Manage your Google Flow credits)
- https://support.google.com/flow/answer/16352836?hl=en (Flow models & supported features; Nano Banana Pro retires 2026-12-22)
- https://support.google.com/flow/answer/16935308?hl=en (projects, assets, collections, characters, download project)
- https://blog.google/innovation-and-ai/models-and-research/google-labs/google-flow-agent-preview/ (2026-12-15 agent early access)
- https://ppc.land/google-flow-adds-nano-banana-3-taking-image-upscaling-to-8k/ (2026-12-08 Nano Banana 3)
- https://blog.google/innovation-and-ai/models-and-research/google-labs/flow-updates (May 2026: Gemini Omni, Flow Tools, mobile)
- https://blog.google/innovation-and-ai/models-and-research/google-labs/flow-updates-february-2026/
- https://workspaceupdates.googleblog.com/2026/01/flow-available-additional-google-service-workspace.html
- https://ai.google.dev/gemini-api/docs/veo.md.txt (Veo 3.1 preview shut down 2026-10-22)
- https://ai.google.dev/gemini-api/docs/models/gemini-omni-flash.md.txt (`gemini-omni-1.2-flash`)
- https://github.com/ffroliva/gflow-cli (README; docs/DIRECT_TRANSPORT.md; docs/ARCHITECTURE.md; docs/ACCOUNT_SAFETY.md; CHANGELOG.md)
- gflow-cli spikes: docs/superpowers/spikes/2026-09-05-migrated-host-wire-protocol.md, 2026-10-22-labs-session-oracle-gone.md, 2026-11-09-page-free-reads.md, 2026-11-10-at-token-source.md, 2026-11-10-cookie-jar-and-wire-cookies.md
- gflow-cli issues: https://github.com/ffroliva/gflow-cli/issues/639, /906, /1023, /1192, /1371, /1912; PR /pull/1205
- Competitors: https://github.com/abdureda1999-ai/google-flow-mcp, https://github.com/miyakejima/google-flow-mcp, https://github.com/Mitanshp5/Google-Flow_MCP, https://github.com/RohaanA/google-flow-mcp, https://github.com/ParkSangGwon/google-flow-mcp, https://github.com/roshanarnav25-sloth/google-flow-mcp, https://github.com/ByteLandTechnology/flow-mcp, https://github.com/molkex/mcp-flow-google, https://github.com/useapi/google-flow-api, https://github.com/duckmartians/G-Labs-Studio, https://pypi.org/project/gflow-cli/, https://jsr.io/@lechcher/gflow-cli@1.3.0
- Pain points: https://discuss.ai.google.dev/t/glitch-causing-generation-to-fail-credits-permanently-deducted-support-refuses-to-escalate/179628, https://discuss.ai.google.dev/t/ultra-subscriber-google-flow-agent-mode-batch-generation-failing-with-something-went-wrong-for-5-days-credits-deducted-zero-output/173355, https://discuss.ai.google.dev/t/flow-video-generation-fails-at-99-since-thursday-google-ai-pro/173721, https://discuss.ai.google.dev/t/bug-report-flow-api-queue-deadlock-persistent-403-unusual-activity-lockout/173304, https://discuss.ai.google.dev/t/google-flow-account-flagged-for-unusual-activity-pro-subscriber-lockout/198249, https://discuss.ai.google.dev/t/sticky-project-usage-security-throttles/174337, https://discuss.ai.google.dev/t/flow-generation-blocked-on-google-ai-pro-account-800-credits-expired-unused/187021

### Unverified / to confirm in Phase 1.7 (browser-sniff on flow.google.com)
- The `UpteDb` page-token slot and whether `Zzl0ze` paginates.
- The `jwpduf` failure status codes; only 6, 2 and 3 have been observed.
- The wire for characters and collections on flow.google.com (gflow drives the UI for these).
- Whether a cookie jar exported from the user's Chrome survives without a running browser (DBSC / `*PSIDTS` rotation), and for how long.
- Whether the Veo 3.1 Fast and Quality removal is permanent for all tiers. The help pages list only Omni 1.2 and Veo 3.1 Lite; a third-party date of 2026-12-05 is not confirmed by Google.
- All gflow measurements were on Windows. macOS and Linux behavior is unmeasured upstream.

## Reachability Gate
- Decision: PASS
- Evidence: GET https://flow.google.com/ -> 200; authenticated replay of nzlxg/UpteDb/HTrJv/Zzl0ze -> 200 with cookies + at, 401 without (plain HTTP, 2026-12-21).
- Probe-safe endpoint used: POST batchexecute?rpcids=nzlxg (credits read)
