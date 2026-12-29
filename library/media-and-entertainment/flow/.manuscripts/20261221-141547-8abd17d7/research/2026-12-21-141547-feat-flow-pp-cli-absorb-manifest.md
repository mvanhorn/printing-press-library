# Flow CLI Absorb Manifest (reprint, 2026-12-21)

Sources: gflow-cli (ffroliva, PyPI gflow-cli), google-flow-mcp variants (abdureda1999-ai, miyakejima, Mitanshp5, RohaanA, ParkSangGwon, ByteLandTechnology), useapi google-flow-api, Chrome Web Store bulk extensions.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Login from browser cookies + status | gflow-cli `auth login/status` | flow-pp-cli auth login | Imports Google cookies (cookies file / FLOW_COOKIES), scrapes `at` per run, no browser at runtime |
| 2 | Signed-out / WAF diagnosis with typed exits | gflow-cli error envelope | flow-pp-cli doctor | Typed exit codes (auth, WAF "unusual activity", rate limit, zero balance), `--json` |
| 3 | Credit balance | gflow-cli `credits`, google-flow-mcp get_credits | (generated endpoint) credits get | Balance + daily allowance + refresh time, offline last-known value |
| 4 | Model catalog with retirement dates | gflow-cli `models list` | (generated endpoint) models list | Cached catalog, retirement warnings |
| 5 | Plan entitlements | gflow-cli doctor | (generated endpoint) models entitlements | Shows which models/features the plan unlocks |
| 6 | List projects | gflow-cli `project list`, every MCP list_projects | (generated endpoint) projects list | Paged, synced to SQLite, FTS on titles |
| 7 | Get project | MCP get_project | (generated endpoint) projects get | `--select` narrowing |
| 8 | Create project | gflow-cli `project create` | (generated endpoint) projects create | `--dry-run`, not retried on ambiguous failure |
| 9 | List project media + queue | gflow-cli `data list`, MCP list_media | (generated endpoint) media list | Synced, status-decoded, offline search |
| 10 | Media status + signed URL | gflow-cli `video status` | (generated endpoint) media get | Decoded status, URL expiry surfaced |
| 11 | Trash / restore media | gflow-cli `media trash/restore` | (generated endpoint) media trash | `--dry-run`, batch from stdin |
| 12 | Download media (720p original, GIF) | gflow-cli download, Chrome extensions auto-download | flow-pp-cli media download | Bulk, resumable, skips already-downloaded files |
| 13 | Agent sessions list | Flow UI session history | (generated endpoint) sessions list | Scriptable |
| 14 | Flow Tools catalog | Flow UI Tools | (generated endpoint) tools list | Searchable offline |
| 15 | Style presets | Flow UI styles | (generated endpoint) styles list | Searchable offline |
| 16 | Local media catalog sync | gflow-cli `data sync` | (behavior in flow-pp-cli sync) projects + media into SQLite | Incremental, FTS5 |
| 17 | Generation (t2v, i2v, t2i, extend, upscale) | gflow-cli direct+headless mint, all MCPs via browser | (stub - reCAPTCHA token needs live page; no resident browser allowed) flow-pp-cli queue handoff opens the user's browser at the project | Honest hand-off instead of silent automation |
| 18 | JSON batch / multi-scene manifest | gflow-cli `movie run`, batch JSON | flow-pp-cli queue add | Versioned local queue with cost estimate |
| 19 | MCP server, no-spend mode | gflow-cli MCP `--no-spend`, 12 MCP servers | (generated endpoint) flow-pp-mcp server mirrors the CLI tree; read-only tools annotated, writes gated | Typed tools mirror the CLI tree |
| 20 | `--json` everywhere / help tree | gflow-cli | (generated endpoint) global --json/--agent/--select flags on every command | Agent-native output |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Failed-generation charge audit (9/10) | reconcile | hand-code | Joins local credit snapshots (nzlxg) × synced media status × catalog prices into a charged yes/no/maybe list | Use this command to audit whether failed or stuck generations were charged, by comparing credit-balance snapshots with media status in a time window. Do NOT use it to total estimated spend per project or model; use 'spend' instead. Do NOT use it to wait on generations still running; use 'watch' instead. |
| 2 | In-flight batch watch (9/10) | watch | hand-code | In-flight set from local store (status 6/2), aggregate live as29s/jwpduf polling with --stale and --timeout | Use this command to wait on generations that are still running and see which finish, fail, or stall. Do NOT use it to attach finished media to queue items; use 'queue collect' instead. Do NOT use it to audit charges; use 'reconcile' instead. |
| 3 | Queue cost, affordability and validity check (9/10) | queue estimate | hand-code | Local queue file × live HTrJv prices/retirements × yBhWQ entitlements × nzlxg balance | Use this command to price and validate a specific prepared queue file before handing it off. Do NOT use it to see what the current balance buys in general; use 'credits runway' instead. |
| 4 | Hand-off result matcher (8/10) | queue collect | hand-code | Diffs live Zzl0ze listing against the local versioned queue file and writes workflow ids back | Use this command after handing off a queue, to attach the media Flow produced to each queue item and see which items never produced anything. Do NOT use it to wait for generations still running; use 'watch' instead. |
| 5 | What the balance buys, and what expires (9/10) | credits runway | hand-code | nzlxg × yBhWQ × HTrJv with Flow's per-second/tiered pricing math | Use this command to see what the current balance buys on each available model and what expires at the next refresh. Do NOT use it to price a specific queue file; use 'queue estimate' instead. |
| 6 | Lockout-risk pacing check (9/10) | pace | hand-code | Local time-window counts vs measured "unusual activity" thresholds + free-tier peak window | none |
| 7 | Spend rollup (6/10) | spend | hand-code | Local media × model prices × project GROUP BY with failed/re-roll columns (current prices, labeled estimate) | Use this command for an estimated credit rollup by project, model, or week from synced media. Do NOT use it to audit whether failed generations were charged; use 'reconcile' instead. Do NOT use it to price a planned batch; use 'queue estimate' instead. |

### Hand-built absorbed commands (not spec-emitted)
- `auth login` (cookie import from --cookies-file / FLOW_COOKIES), `media download` (bulk, resumable, signed-URL refresh), `queue add` (versioned local queue), `queue handoff` (stub-honest: opens the user's browser at the project with the prompt copied; no headless submit).

### Stubs
- #17 generation submit: (stub - reCAPTCHA Enterprise token needs a live page; resident/hidden browser not allowed) — replaced by `queue handoff`.

### Prior features dropped at reprint (user can override)
- `script draft-prompts`, `episode import`, `mux`, `drive import`, `scenes gaps` — prior printer's Scribe/audio-drama/Drive pipeline or dead labs.google wire. `video watch` reframed to `watch`; `queue estimate` kept.
