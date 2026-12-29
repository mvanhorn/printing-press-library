# Flow Browser-Sniff Report (2026-12-21)

## 1. User Goal Flow
- Goal: see what is in my Flow account (projects, media/queue, credits, models) without opening the web UI.
- Steps completed: home -> Projects tab -> open project -> All media / Characters / Scenes / Library / Tools / Trash / session history -> account panel (credits) -> project settings menu -> agent settings -> image + video model defaults pickers -> home.
- Steps skipped: any generation (spends credits, reCAPTCHA-gated), project create/trash (account writes; shapes taken from gflow-cli measurements instead), asset search (search box not reachable via snapshot).
- Coverage: 10 of 12 planned read steps.

## 2. Pages & Interactions
1. `/` (Quick Flows) — dismissed onboarding tour.
2. `/` Projects tab — listed projects (`UpteDb`).
3. `/project/<id>` — opened project (`ngNC2`, `Zzl0ze`, `mrlkwd`, `HTrJv`, `yBhWQ`, `tRARke`, `orwuxb`).
4. Project nav: All media, Characters, Scenes, Library, Tools, Trash, session history.
5. Account details panel — credits display ("50 Google Flow credits", daily refresh) (`nzlxg`).
6. Settings menu — grid/batch view, S/M/L tile size (client-only).
7. Agent settings — confirm-before-generate radio; image defaults (Nano Banana 2 Lite / 2.1 / 3, aspect, x1-x4 outputs); video defaults (Omni 1.2 Flash, 16:9, 1 output).

## 3. Browser-Sniff Configuration
- Backend: agent-browser 0.45.1, headed Brave 159 (`--executable-path`). browser-use 0.x CLI changed to a Python-stdin interface incompatible with the capture recipe; not used.
- Auth transfer: Google blocked interactive sign-in in the automated browser; a user's manual DevTools HAR came back empty (0 entries). With explicit user approval, google.com cookies were decrypted from the user's Brave profile into `$SESSION_DIR/google-state.json` (0600, outside discovery) and loaded via `--state`.
- Capture: `agent-browser network har start/stop`; HAR kept in `$SESSION_DIR` (agent-browser strips Cookie headers).
- Pacing: ~1 interaction per 3 s; no 429s. Replay: 8 direct requests at ~1 req/s.
- Proxy-envelope pattern: not applicable; Google `batchexecute` RPC envelope (`f.req=[[[rpcid, json-args, null, "generic"]]]`, `at` CSRF form field).

## 4. Endpoints Discovered (all `POST /_/AiSandboxAngularFrontend/data/batchexecute?rpcids=<id>`, auth-required)
| rpcid | purpose | args | status |
|---|---|---|---|
| `nzlxg` | credit balance `[balance, ?, ?, ?, null, daily_allowance, [refresh_s, ns]]` | `[]` | 200 |
| `UpteDb` | list projects `[[[id,[title,null,[created_s,ns]]]...]]` | `["projects/*", page_size=21, null, 3, null, null, [1]]` | 200 |
| `ngNC2` | get project | `["tools/PINHOLE/projects/<id>"]` | 200 |
| `Zzl0ze` | project workspace: media + queue records, characters, voices | `["projects/<id>", null, null, null, [1]]` | 200 |
| `mrlkwd` | agent sessions of a project | `["<id>"]` | 200 |
| `HTrJv` | model catalog (41 KB; codenames e.g. `macaron_cookie`, `paper_volcano`) | `[]` | 200 |
| `yBhWQ` | model/feature entitlements `[["veo_3_1_lite",1],["upsample_2k",1],...]` | `[]` | 200 |
| `tRARke` | Flow Tools catalog (43 KB) | `[]` | 200 |
| `orwuxb` | style presets | `[]` | 200 |
| `cPZSdc` | announcements/banners | `[]` | 200 |
| `xI9TVb` | user preferences | `["userPreferences/"]` | 200 |
| `QLXvEd` | account menu config | `[[],[1,2,3],[1],1]` | 200 |
| `Yizz8d` | ToS acknowledgement version | `[]` | 200 |
| `o30O0e` | People API profile (name/email/photo) — PII, not exposed | `[["me"],...]` | 200 |
| `WuwhI` | telemetry — skip | | 200 |
| `NfrxTb`,`KV2T2d`,`ve2Lsc`,`DTaVef`,`LPzVkd`,`qJcgMc` | feature flags / small checks | | 200 |
Not captured (from gflow-cli measured docs): `jHPbke` create project, `pGCYOe` media trash/restore, `as29s` media status + signed mp4 URL, `QZasKb` GIF, `jwpduf` progress poll; generation `ogiZ0b`/`YhhmEf`/`eb1hJf`/`p0UkFb`/`jIps6` (reCAPTCHA token in f.req).

## 5. Traffic Analysis
- Protocols: `google_batchexecute` (0.95).
- Auth signals: cookies only (names: SID, __Secure-1PSID, __Secure-1PSIDTS, __Secure-3PSID, SAPISID, HSID, SSID, APISID on .google.com; OSID, __Secure-OSID on flow.google.com, set by the shell GET redirect). CSRF `at` = `WIZ_global_data.SNlM0e`, plus `f.sid` = `FdrFJe`, `bl` = `cfb2h`, all scraped from the `GET /` shell.
- Protection: reCAPTCHA Enterprise script loads on every page (analyzer flagged `browser_required`); it is only consumed by generation RPCs. Reads replay without it (Step 2d).
- Generation hints: `has_rpc_envelope`, `weak_schema_confidence` (positional arrays).
- Generic sniffer collapsed all RPCs into one `/_/{__id}/data/batchexecute` endpoint; spec is hand-written instead (notebooklm library pattern).

## 6. Coverage Analysis
Exercised: projects, project workspace/media, sessions, credits, models, entitlements, tools, styles, prefs. Missed: media status/download (`as29s`/`QZasKb`, project had no media), writes, search, collections contents.

## 7. Response Samples
- `nzlxg`: `[50,3,8,1,null,50,[1797961409,290217000]]`
- `UpteDb`: `[[["<uuid>",["Flow Project",null,[1780334859,757862000]]]]]`
- `yBhWQ`: `[[["veo_3_1_lite",1],["upsample_2k",1],["paper_volcano",1],...]]`
Full direct responses kept in `$SESSION_DIR/direct-response-*.json` (not archived).

## 8. Rate Limiting Events
None. Research note: Google refuses with "unusual activity" on bursts (~14 submits/90 s, ~90 images/day) — keep a conservative limiter.

## 9. Authentication Context
Authenticated (cookie import from user's Brave). Cookie auth validated (Step 2d): `nzlxg`, `UpteDb`, `HTrJv`, `Zzl0ze` -> 200 with cookies + scraped `at`, 401 without, via plain Python stdlib HTTP (no browser, no TLS impersonation). Runtime: standard HTTP + cookie import (`auth login` from browser cookies) + shell scrape for `at`/`f.sid`/`bl`. Session state stays in `$SESSION_DIR`, excluded from manuscripts.
