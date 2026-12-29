## Customer model

Brief sections used: Users, Top Workflows, User pain points, Reachability Risk, Codebase Intelligence. There is no `## User Vision` section, so source (e) is skipped. A `## Codebase Intelligence` section exists (a direct gflow-cli read rather than DeepWiki), so source (f) applies. This is a reprint, so source (d) is mandatory.

### Persona A: An Ultra or Pro subscriber who makes 20–40 Omni or Veo clips a week for short-form ads and character-consistent series

**Today (without this CLI):** They keep flow.google.com open in one tab per client project and click through each project's grid to see what finished. A clip stuck at 99% means refreshing until it either lands or quietly disappears. They watch the credit counter by eye before and after a batch, and they cannot tell whether a failed generation was charged.

**Weekly ritual:** Draft a batch of shots, check that the balance covers it, submit the shots in the browser, come back later, pull the finished clips, re-roll the failures, and work out what the week cost per client.

**Frustration:** Credits disappear for generations that failed or stuck at 99%, and there is no audit trail to show support. The forum threads /t/179628, /t/173355, /t/173721 and /t/173729 describe this exact case.

### Persona B: A free-tier or Plus user rationing 50 credits a day plus a monthly top-up

**Today (without this CLI):** They check the balance in the UI and do mental math against prices that are now per second for Omni (360p at 1 credit/s, 720p at 3 credits/s, 2× for seconds 11–15) and per generation for Veo 3.1 Lite. They avoid the free-tier peak window (about 14:00–17:00 UTC) by memory. Sometimes monthly credits expire unused; one thread reports 800 credits expired (/t/187021).

**Weekly ritual:** Check the balance daily, plan which model and duration fit today's allowance, submit a few generations, and keep an eye on the monthly refresh date.

**Frustration:** The UI does not say what the balance actually buys in seconds or shots on each live model, or what expires next. Models retire under them too: Omni 1.1 was retired on 2026-12-07, and Nano Banana Pro retires on 2026-12-22.

### Persona C: A heavy batcher who uses Chrome extensions (FlowForge Pro, AutoKuak) and gets hit by "unusual activity" lockouts

**Today (without this CLI):** They paste prompt lists into an in-page extension, fire bursts of submits, and sometimes get a `PUBLIC_ERROR_UNUSUAL_ACTIVITY` card that lasts about 20 minutes, or a "Come back tomorrow" (/t/188404, /t/173304, /t/198249). They have no idea how close they are to the thresholds gflow measured: more than 8 submits in 120 s, about 90 images a day per profile, and a 14-submit burst in 90 s.

**Weekly ritual:** Run several batch sessions, each with many submits, then collect and download the results.

**Frustration:** The throttle state is invisible until they are already locked out, and afterwards they cannot tell which submits from the burst actually produced media.

### Persona D: A Claude or MCP agent builder who wants Flow state in an agent loop without spending credits

**Today (without this CLI):** They choose among 12+ Flow MCP servers that drive a hidden Chrome over CDP, or pay a relay (useapi.net, openflowmcp.com). gflow's reads need Chrome, or a macOS Keychain prompt.

**Weekly ritual:** Ask an agent "what finished, what failed, what did it cost, what can I still afford" across projects, as part of a production pipeline.

**Frustration:** There is no read-only, browserless, no-spend tool that answers compound questions in one call; each answer takes several RPC-shaped tool calls plus hand math.

## Candidates (pre-cut)

| # | Name | Command | Description | Persona | Source | Long Description | Inline verdict |
|---|------|---------|-------------|---------|--------|------------------|----------------|
| 1 | Failed-generation charge audit | `reconcile` | Compares credit-balance snapshots (`nzlxg`) with media created in the same window (`Zzl0ze`/`as29s`, status and model and duration) priced from the live catalog (`HTrJv`). Lists failed or stuck items with `charged: yes/no/maybe` and the unexplained credit delta. | A, D | (a) persona A, (f) gflow `charged:` envelope | Use this command to audit whether failed or stuck generations were charged, by comparing credit-balance snapshots with media status in a time window. Do NOT use it to total estimated spend per project or model; use 'spend' instead. Do NOT use it to wait on generations still running; use 'watch' instead. | Keep. Verifiability flag: balance deltas also move on refresh events, so the output must say "maybe" rather than guess. Needs a `credit_snapshot` table (a minor data-model addition). |
| 2 | In-flight batch watch | `watch` | Finds every media item with status 6 or 2 across synced projects (or the ids in a `--queue` file), polls `as29s`/`jwpduf` at the app's 5 s cadence with backoff, and prints one aggregate progress table. Exits when all items are terminal or after `--timeout`; flags items past `--stale` as stuck. | A, C | (d) prior-reframe of `video watch`, (a) | Use this command to wait on generations that are still running and see which finish, fail, or stall. Do NOT use it to attach finished media to queue items; use 'queue collect' instead. Do NOT use it to audit charges; use 'reconcile' instead. | Keep. Descoped from "monitor" to a bounded poll with `--timeout`. |
| 3 | Stuck-job lister | `media stuck` | Lists synced media with status not equal to 3 that are older than N minutes. | A | (c) | none | Kill (sibling of `watch`): the same set is `watch --stale 30m` without polling. |
| 4 | Queue cost, affordability and validity check | `queue estimate` | Prices each queue item from the live `HTrJv` catalog (Omni per second plus the 2× rule for seconds 11–15, Veo Lite per generation, tier discounts) against the live balance. It also flags retired models, models outside the plan's entitlements (`yBhWQ`), durations outside the model's range (Omni 3–15 s, Veo Lite 4/6/8 s) and Ultra-only 4K. | A, B | (d) prior-keep, (b) | Use this command to price and validate a specific prepared queue file before handing it off. Do NOT use it to see what the current balance buys in general; use 'credits runway' instead. | Keep. It absorbs the "queue lint" idea. Credits are always read live, never cached. |
| 5 | Queue validator | `queue lint` | Checks queue items for retired models, entitlement gaps and duration ranges. | A | (b) | none | Kill (folded into `queue estimate`): two commands over the same queue file would split one pre-flight into two calls. |
| 6 | Hand-off result matcher | `queue collect` | After `queue handoff`, re-reads the project listing (`Zzl0ze`), matches new media to queue items by prompt text, model key, aspect and a created-after-handoff timestamp, and writes `workflow_id`/status back into the versioned queue file. Unmatched items are listed. | A, C | (a), brief Build Priority 4 | Use this command after handing off a queue, to attach the media Flow produced to each queue item and see which items never produced anything. Do NOT use it to wait for generations still running; use 'watch' instead. | Keep. The match is mechanical (exact or normalized prompt plus model plus time window), with no NLP. |
| 7 | What the balance buys, and what expires | `credits runway` | Joins the live balance and refresh date (`nzlxg`), the plan entitlements (`yBhWQ`) and catalog prices (`HTrJv`) into "N seconds of Omni 720p / M Veo Lite clips / image quota left", plus credits expiring before the next refresh. | B, D | (a) persona B, (b) | Use this command to see what the current balance buys on each available model and what expires at the next refresh. Do NOT use it to price a specific queue file; use 'queue estimate' instead. | Keep. It joins three RPCs plus pricing math, so it is not a rename of `credits get`. |
| 8 | Lockout-risk pacing check | `pace` | Counts generations created in the last 120 s, 1 h and 24 h from synced media timestamps, compares them with gflow's measured thresholds (more than 8 submits in 120 s, about 90 images a day, 14 in 90 s), shows whether the free-tier peak window is active, and prints the safe next-submit time. | C, A | (f) gflow ACCOUNT_SAFETY / rate-limit notes, (a) persona C | none | Keep. The thresholds are embedded empirical reference values (`// pp:novel-static-reference`) and the output must label them as heuristics. Verifiability flag. |
| 9 | Spend rollup | `spend` | Estimated credits per project, model and week, from synced media × the current catalog price, with failed and re-rolled attempts broken out. | A | (c) | Use this command for an estimated credit rollup by project, model, or week from synced media. Do NOT use it to audit whether failed generations were charged; use 'reconcile' instead. Do NOT use it to price a planned batch; use 'queue estimate' instead. | Keep, but flag that prices are current, not historical. |
| 10 | Re-roll waste report | `prompts rerolls` | Groups media by normalized prompt and counts the attempts per prompt. | A | (c) | none | Kill (sibling of `spend`): `spend`'s re-roll breakdown covers it; on its own it is monthly curiosity. |
| 11 | Export with metadata sidecars | `media export` | Bulk download plus a JSON sidecar per file (prompt, model, project). | A | (b) | none | Kill: absorbed by manifest #12 `media download` (bulk, resumable); sidecars belong as a flag there. |
| 12 | Cross-project prompt search | `media search` | Offline FTS over prompts and titles across projects. | A, D | (c) | none | Kill: absorbed by manifest #9/#16 and the framework `search "term" --type media`. |
| 13 | Trash cleanup candidates | `media cleanup` | Lists failed and superseded re-rolls as `media trash` stdin input. | A | (c) | none | Kill: run monthly at most; manifest #11 already takes ids on stdin. |
| 14 | Since-last-sync digest | `digest` | New finished media, failures and the credit delta since the last sync. | D, A | (c) | none | Kill: overlaps `reconcile` (failures plus delta) and the `sync` summary; a third credits-adjacent tool would confuse agent tool choice. |
| 15 | Character reference gaps | `characters gaps` | Characters missing reference images per project. | A | (d) prior-reframe of `scenes gaps` | none | Kill (auth/verifiability): the characters wire on flow.google.com is unmeasured (brief "Unverified" list). |
| 16 | BYO-key official generation | `generate --gemini` | Generates with `gemini-omni-1.2-flash` through the official API. | A, D | (b) brief Product Thesis "Optional" | none | Kill (external service plus scope creep): separate pay-per-call billing, the outputs are not Flow assets, and it is a different product. |
| 17 | Extend/upscale lineage | `media lineage` | Shows chains of extended or upscaled derivatives. | A | (f) | none | Kill (verifiability): the parent-reference slot in the media record is unconfirmed. |
| 18 | Local clip assembly | `assemble` | Concatenates finished clips with ffmpeg. | A | (d) prior-reframe of `mux` | none | Kill: needs an external ffmpeg binary, gflow already ships it, it is not transcendence over Flow data, and Flow has its own scene builder. |
| 19 | Shot list import | `queue import` | Converts a CSV or markdown shot list into a queue file. | A | (d) prior-reframe of `script draft-prompts` | none | Kill: manifest #18 `queue add` already takes a batch/manifest file; the Scribe-specific parsing does not generalize. |
| 20 | Drive folder upload | `drive import` | Uploads a local Drive folder's images into a project. | A | (d) prior | none | Kill: upload (`maseQ`) is unmeasured and the Drive tie-in was specific to the prior printer. |

## Survivors and kills

### Pass 3 answers per survivor

**`reconcile`**
1. Weekly use: yes. Persona A runs it after each weekly batch; every failed generation raises the "was I charged?" question.
2. Wrapper vs leverage: leverage. No single RPC answers it; it joins snapshots, media status and catalog prices.
3. Transcendence: local SQLite (`credit_snapshot` × `media` × `model`) plus agent-shaped `charged:` output.
4. Sibling kill: `digest`, which overlapped on failures plus credit delta.
5. Buildability: hand-code. `// pp:data-source local`. Drain-first: scan the snapshots into a slice and close the rows, then query media per window. Call `hintIfUnsynced`/`hintIfStale` on `media`.
6. Long description: siblings `spend` and `watch` both survive. Valid.

**`watch`**
1. Weekly use: yes. Persona A and persona C run it every batch session.
2. Wrapper vs leverage: leverage. It aggregates N `as29s`/`jwpduf` polls over the in-flight set selected from the local store.
3. Transcendence: local SQLite (in-flight set) plus an agent-shaped aggregate table.
4. Sibling kill: `media stuck`, which became `--stale`.
5. Buildability: hand-code. `// pp:data-source live` for the polling; the in-flight id set is read from the store, so it stays unannotated if it validates `--data-source` in its own RunE. The plan is live, with the local id source documented.
6. Long description: siblings `queue collect` and `reconcile` survive. Valid.

**`queue estimate`**
1. Weekly use: yes, before every batch (A, B).
2. Wrapper vs leverage: leverage. It joins the queue file with the live catalog, entitlements and balance.
3. Transcendence: cross-source join (local queue file × `HTrJv` × `yBhWQ` × `nzlxg`) plus a service-specific pricing pattern (per-second Omni, 2× for seconds 11–15, tier discounts).
4. Sibling kill: `queue lint`, folded in.
5. Buildability: hand-code. `// pp:data-source live` (credits are never cached).
6. Long description: sibling `credits runway` survives. Valid.

**`queue collect`**
1. Weekly use: yes. Every hand-off batch ends with collect (A, C).
2. Wrapper vs leverage: leverage. It diffs the listing against the queue file and writes back.
3. Transcendence: cross-source join (local versioned queue × live `Zzl0ze` listing).
4. Sibling kill: `queue import`, covered by `queue add`.
5. Buildability: hand-code. `// pp:data-source live`. It writes the queue file only, not `store.Upsert` inside a tx; it calls the media upsert after the file write and treats upsert errors as failures.
6. Long description: sibling `watch` survives. Valid.

**`credits runway`**
1. Weekly use: yes, often daily for persona B; persona D's agent calls it before any plan.
2. Wrapper vs leverage: leverage. Three RPCs plus pricing math; `credits get` (manifest #3) only returns the balance.
3. Transcendence: a service-specific content pattern (Flow's tiered and per-second credit economics and monthly expiry) plus agent-shaped output.
4. Sibling kill: `digest`.
5. Buildability: hand-code. `// pp:data-source live`.
6. Long description: sibling `queue estimate` survives. Valid.

**`pace`**
1. Weekly use: yes. Persona C checks it before and during every batch session.
2. Wrapper vs leverage: leverage. No RPC exposes throttle state; it is computed from media timestamps against measured thresholds.
3. Transcendence: local SQLite time-window counts plus a service-specific pattern (the WAF "unusual activity" windows and the free-tier peak hours).
4. Sibling kill: `media cleanup`.
5. Buildability: hand-code. `// pp:data-source local`; the threshold table is marked `// pp:novel-static-reference`. Call `hintIfStale` with a tight default max-age, because a stale store makes it wrong.
6. Long description: none.

**`spend`**
1. Weekly use: yes, for persona A's weekly per-client cost tally. This is a soft pass: weekly only for the agency-style user.
2. Wrapper vs leverage: leverage. A local GROUP BY with a price join; the framework `analytics` has no price join.
3. Transcendence: local SQLite (`media` × `model` × `project`).
4. Sibling kill: `prompts rerolls`, folded in as a breakdown column.
5. Buildability: hand-code. `// pp:data-source local`. Drain-first: aggregate rows into structs, then resolve project titles.
6. Long description: siblings `reconcile` and `queue estimate` survive. Valid.

### Survivors

| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description | Persona | Source |
|---|---------|---------|-------|--------------|--------------|----------|------------------|---------|--------|
| 1 | Failed-generation charge audit | `reconcile` | 9/10 (3/3/1/2) | hand-code | Uses local `credit_snapshot` rows (recorded from `nzlxg` on every live credits read and on sync) joined with synced `media` status and model and duration, priced from the `HTrJv` catalog, to compute per-window expected against observed spend and a `charged: yes/no/maybe` list for non-done items, with no external dependencies. | Forum /t/179628, /t/173355, /t/173721, /t/173729 (credits charged for failures); gflow `charged:`/`next_action:` error envelope; brief Top Workflow 3 | Use this command to audit whether failed or stuck generations were charged, by comparing credit-balance snapshots with media status in a time window. Do NOT use it to total estimated spend per project or model; use 'spend' instead. Do NOT use it to wait on generations still running; use 'watch' instead. | A, D | new |
| 2 | In-flight batch watch | `watch` | 9/10 (3/2/2/2) | hand-code | Uses synced `media` rows with status 6 or 2 (or `--queue` ids) and polls `as29s`/`jwpduf` live at a 5 s cadence with backoff to compute one aggregate progress table, with `--stale` stuck flags and a `--timeout` exit, with no external dependencies. | Forum /t/173721 ("fails at 99%"); gflow `video status`/`jwpduf` 5 s polling; brief Top Workflow 3 | Use this command to wait on generations that are still running and see which finish, fail, or stall. Do NOT use it to attach finished media to queue items; use 'queue collect' instead. Do NOT use it to audit charges; use 'reconcile' instead. | A, C | prior (reframed from `video watch`) |
| 3 | Queue cost, affordability and validity check | `queue estimate` | 9/10 (3/2/2/2) | hand-code | Uses the local queue file plus live `HTrJv` (prices, retirement dates), `yBhWQ` (entitlements) and `nzlxg` (balance) to compute per-item and total cost, fits/doesn't-fit, and flags for retired models, entitlement gaps or out-of-range durations, with no external dependencies. | Help page 16526234 (per-second Omni pricing, tiers); help page 16352836 (Nano Banana Pro retires 2026-12-22); gflow CHANGELOG (Omni 1.1 retired 2026-12-07); brief Top Workflow 1 | Use this command to price and validate a specific prepared queue file before handing it off. Do NOT use it to see what the current balance buys in general; use 'credits runway' instead. | A, B | prior (kept) |
| 4 | Hand-off result matcher | `queue collect` | 8/10 (3/2/1/2) | hand-code | Uses a live `Zzl0ze` project listing diffed against the local versioned queue file (normalized prompt + model key + aspect + created-after-handoff) to write `workflow_id`/status into each queue item and list items that never produced media, with no external dependencies. | Brief Build Priority 4 and Product Thesis (auto-collect by diffing the listing); Chrome Web Store auto-download extensions (FlowForge Pro, AutoKuak) | Use this command after handing off a queue, to attach the media Flow produced to each queue item and see which items never produced anything. Do NOT use it to wait for generations still running; use 'watch' instead. | A, C | new |
| 5 | What the balance buys, and what expires | `credits runway` | 9/10 (3/2/2/2) | hand-code | Uses live `nzlxg` (balance, refresh time), `yBhWQ` (plan) and `HTrJv` (prices) to compute seconds or clips affordable per available model, remaining image quota, and credits expiring before the next refresh, with no external dependencies. | Forum /t/187021 (800 credits expired unused); help page 16526234 (tiers, per-second pricing, no rollover) | Use this command to see what the current balance buys on each available model and what expires at the next refresh. Do NOT use it to price a specific queue file; use 'queue estimate' instead. | B, D | new |
| 6 | Lockout-risk pacing check | `pace` | 9/10 (3/3/1/2) | hand-code | Uses synced `media` created timestamps counted over 120 s, 1 h and 24 h windows against gflow's measured thresholds (embedded static reference) and the free-tier peak window to compute a risk level and the earliest safe next-submit time, with no external dependencies. | gflow ACCOUNT_SAFETY plus rate-limit notes (more than 8 submits in 120 s, ~90 images a day, 14 in 90 s, 20-minute refusal window); forum /t/173304, /t/198249, /t/174337, /t/188404; gflow #906 | none | C, A | new |
| 7 | Spend rollup | `spend` | 6/10 (2/2/1/1) | hand-code | Uses synced `media` (model key, duration, status, project) joined to the `model` catalog prices to compute estimated credits per project, model or week, with failed and re-roll attempts as separate columns, with no external dependencies. | Help page 16526234 (pricing complexity); prior research rationale (multiple client projects on a shared credit pool) | Use this command for an estimated credit rollup by project, model, or week from synced media. Do NOT use it to audit whether failed generations were charged; use 'reconcile' instead. Do NOT use it to price a planned batch; use 'queue estimate' instead. | A | new |

### Killed candidates

| Feature | Kill reason | Closest surviving sibling |
|---------|-------------|---------------------------|
| `media stuck` | It is `watch --stale` without polling; a separate command adds nothing. | `watch` |
| `queue lint` | Validity checks run over the same queue file as pricing, so they are folded in to keep the pre-flight to one call. | `queue estimate` |
| `prompts rerolls` | Monthly curiosity on its own; the re-roll counts live as a breakdown in `spend`. | `spend` |
| `media export` | Absorbed by manifest #12 `media download`; sidecars belong as a flag there. | `queue collect` |
| `media search` | Absorbed by manifest #9/#16 and the framework `search "term" --type media`. | `spend` |
| `media cleanup` | Used monthly at most, and manifest #11 `media trash` already takes ids on stdin. | `pace` |
| `digest` | Overlaps `reconcile` and the sync summary; a third credits-adjacent tool hurts agent tool selection. | `reconcile` |
| `characters gaps` | The characters wire on flow.google.com is unmeasured, so it is not buildable or verifiable now. | `queue estimate` |
| `generate --gemini` | An external paid service with separate billing; its outputs are not Flow assets (scope creep). | `queue estimate` |
| `media lineage` | The parent-reference slot in the media record is unconfirmed, so it cannot be verified. | `watch` |
| `assemble` | Needs an external ffmpeg binary, is already shipped by gflow, and is not transcendence over Flow data. | `queue collect` |
| `queue import` | Covered by manifest #18 `queue add`; the shot-list parsing was prior-printer specific. | `queue estimate` |
| `drive import` | Upload `maseQ` is unmeasured and the Drive tie-in was specific to the prior printer. | `queue collect` |

## Reprint verdicts

| Prior feature | Prior command | Verdict | Justification |
|---------------|---------------|---------|---------------|
| Beat-to-prompt drafter | `script draft-prompts` | Drop | It parses the prior printer's Scribe `recap_script.json` format; no current persona uses Scribe, and the generic shot-list import is covered by `queue add`. |
| Episode import | `episode import` | Drop | It was the prior printer's two-Drive-folder audio-drama ritual; it has no persona fit and depends on unmeasured upload `maseQ`. |
| Audio mux-back | `mux` | Drop | It overlays an external audio drama, a niche workflow; the generic version needs ffmpeg and is not transcendence over Flow data. |
| Queue credit-affordability check | `queue estimate` | Keep | It fits personas A and B (9/10); the command is reused unchanged and extended with retirement, entitlement and duration checks against the live `HTrJv`/`yBhWQ`. |
| Drive import scene auto-tagging | `drive import` | Drop | It is specific to Drive for Desktop, relies on filename-guessed tags, and depends on unmeasured upload; it has no current persona fit. |
| Batch aggregate status watch | `video watch` | Reframe → `watch` | The idea is right (A, C, 9/10), but it no longer requires a batch file: the in-flight set comes from synced media with status 6 or 2 (`--queue` stays optional) and it polls `as29s`/`jwpduf` on the new batchexecute wire. Rename flagged. |
| Scene/character/asset gap check | `scenes gaps` | Drop | It decoded `flow.projectInitialData` from the dead labs.google host; the characters wire on flow.google.com is unmeasured, so it is unbuildable now. |
