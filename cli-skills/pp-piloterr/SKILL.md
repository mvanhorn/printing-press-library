---
name: pp-piloterr
description: "Piloterr's web scraping API from the terminal, plus crawl escalation, one-command domain enrichment, credit estimates and a local cache that stops you paying twice. Trigger phrases: `scrape this page with piloterr`, `enrich this company domain`, `google search results for`, `track amazon price`, `use piloterr`, `run piloterr`."
author: "Josselin"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - piloterr-pp-cli
    install:
      - kind: go
        bins: [piloterr-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/cmd/piloterr-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/developer-tools/piloterr/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# Piloterr — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `piloterr-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install piloterr --cli-only
   ```
2. Verify: `piloterr-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/cmd/piloterr-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Typed commands for Google search, website crawling, rendering, unblocking and screenshots, and structured data from Amazon, LinkedIn, Crunchbase, Trustpilot, Zillow and more. On top: fetch escalates from the crawler to rendering to WebUnlocker only when needed, enrich merges a domain's company data from several sources, and serp track and price track keep snapshots so you see what changed.

## When to Use This CLI

Use this CLI when an agent needs live web data: Google results, a page's HTML from a site that may need JavaScript or bot unblocking, or structured records from Amazon, LinkedIn, Crunchbase, Trustpilot, Zillow and similar sites. It is credit-aware: estimate with cost, reuse cached results with history, and track changes over time with serp track and price track.

## Anti-triggers

Do not use this CLI for:
- Endpoints outside the 46 typed commands: use piloterr-pp-cli request with the documented path, or the official @piloterr/cli
- Bulk crawling of whole websites or sitemaps: Piloterr fetches one URL per call
- Logged-in or account-specific pages: the API scrapes public pages only

## Unique Capabilities

### Workflows people hand-code today
- **`fetch`** — Get any page's HTML in one command: crawler first, headless rendering when the page comes back empty or thin, and WebUnlocker when it is blocked (WebUnlocker works only on domains Piloterr has whitelisted).

  _Reach for this instead of a single website call when you do not know whether a site needs JavaScript rendering or bot unblocking._

  ```bash
  piloterr-pp-cli fetch https://example.com --start auto --agent
  ```
- **`enrich`** — Turn a company domain into one merged profile: company database, LinkedIn, Crunchbase, Trustpilot, tech stack and whois.

  _Use this for lead or account research instead of calling five or six endpoints and merging them yourself._

  ```bash
  piloterr-pp-cli enrich guideflow.com --sources company,linkedin,trustpilot --agent
  ```
- **`serp pages`** — Search Google and fetch the top results' pages in one call, each through the escalation ladder.

  _Use this when an agent needs the content behind search results, not just the links._

  ```bash
  piloterr-pp-cli serp pages 'best electric cars 2024' --top 3 --agent
  ```

### Credit control
- **`cost`** — See how many credits a command or a batch will cost before running it, and whether your balance covers it.

  _Run this before any batch so an agent does not spend credits it cannot afford._

  ```bash
  piloterr-pp-cli cost 'google search' --count 50 --balance
  ```
- **`history`** — List what this CLI already fetched and what it cost, and replay any stored JSON answer offline.

  _Check this before re-fetching: the answer may already be stored for free._

  ```bash
  piloterr-pp-cli history --since 7d --credits --agent
  ```

### Snapshots over time
- **`serp track`** — Record Google rankings for a query and location and see what moved, appeared or dropped since the last check.

  _Use this for weekly rank checks instead of re-running searches and diffing spreadsheets._

  ```bash
  piloterr-pp-cli serp track 'web scraping api' --gl us --hl en --domain piloterr.com --agent
  ```
- **`price track`** — Watch Amazon, Walmart or eBay products and see price, seller and stock changes since the last run.

  _Use this for recurring price monitoring instead of cron scripts that diff CSV files._

  ```bash
  piloterr-pp-cli price track B09DFCB66S --domain com --agent
  ```

## Command Reference

**amazon** — Get and search amazon

- `piloterr-pp-cli amazon product` — One Amazon product by ASIN or URL: title, price, stock, rating and features (100 credits).
- `piloterr-pp-cli amazon product-offer` — Third-party seller offers for one Amazon product, on any Amazon marketplace (100 credits).
- `piloterr-pp-cli amazon search` — Search Amazon products on any marketplace: ASIN, price, rating and position (100 credits).

**bing** — Get and search bing

- `piloterr-pp-cli bing` — Bing search results with location, language and pagination (100 credits).

**company** — Get and search company

- `piloterr-pp-cli company` — Company data by domain: financials, technologies, social profiles and location (100 credits).

**crunchbase** — Get and search crunchbase

- `piloterr-pp-cli crunchbase company-info` — One Crunchbase company profile by URL, slug or domain: funding, investors and headcount (200 credits).
- `piloterr-pp-cli crunchbase funding-rounds` — Funding rounds of a company on Crunchbase: dates, amounts and investors (200 credits).
- `piloterr-pp-cli crunchbase people-info` — One Crunchbase person profile: career history, investments and board seats (200 credits).

**domain** — Get and search domain

- `piloterr-pp-cli domain` — WHOIS record for a domain: registration dates, registrar and name servers (100 credits).

**duckduckgo** — Get and search duckduckgo

- `piloterr-pp-cli duckduckgo` — DuckDuckGo organic results for a query, by region and language (100 credits).

**ebay** — Get and search ebay

- `piloterr-pp-cli ebay product` — One eBay listing by URL or item id: price, seller and availability (300 credits).
- `piloterr-pp-cli ebay search` — Search listings on a supported eBay site: price, seller and pagination (300 credits).

**glassdoor** — Get and search glassdoor

- `piloterr-pp-cli glassdoor` — One Glassdoor company profile by URL or employer id (200 credits).

**google** — Get and search google

- `piloterr-pp-cli google images` — Google Images results for a query: image URL, source page and size (100 credits).
- `piloterr-pp-cli google jobs` — Job listings from Google Jobs for a query and location (100 credits).
- `piloterr-pp-cli google maps` — Places from Google Maps for a query: address, phone, rating and hours (300 credits).
- `piloterr-pp-cli google news` — Google News articles for a query, filtered by topic, location and language (100 credits).
- `piloterr-pp-cli google search` — Google search results: organic listings, knowledge graph and related searches (100 credits).
- `piloterr-pp-cli google search-ai` — Google AI Mode answer for a query: text blocks, references and shopping results (300 credits).
- `piloterr-pp-cli google search-autocomplete` — Google autocomplete suggestions for a query (100 credits).
- `piloterr-pp-cli google shopping` — Google Shopping listings: price, rating, merchant and product id (100 credits).
- `piloterr-pp-cli google videos` — Google Videos results, including YouTube and other video sites (100 credits).

**linkedin** — Get and search linkedin

- `piloterr-pp-cli linkedin company-info` — One LinkedIn company by slug, URL, company id or domain: size, industry and headquarters (100 credits).
- `piloterr-pp-cli linkedin job-info` — One LinkedIn job posting: title, company, location and description (100 credits).
- `piloterr-pp-cli linkedin job-search` — Search LinkedIn job postings by keyword and location (100 credits).
- `piloterr-pp-cli linkedin post-info` — One LinkedIn post: text, author, reactions and comments count (100 credits).
- `piloterr-pp-cli linkedin profile-info` — One public LinkedIn profile: headline, experience and education (100 credits).

**piloterr-jobs** — Poll async jobs (free)

- `piloterr-pp-cli piloterr-jobs <id>` — Status, progress and result of a job started with --is-async (free).

**realtor** — Get and search realtor

- `piloterr-pp-cli realtor` — One property from a Realtor.com listing URL: price, specs, photos and history (200 credits).

**redfin** — Get and search redfin

- `piloterr-pp-cli redfin` — One for-sale Redfin home; pass the URL from a search, which includes the market id (100 credits).

**stats** — Engine health (free)

- `piloterr-pp-cli stats` — Health of an engine or endpoint over the last hour (not scoped to your account) (free).

**trustpilot** — Get and search trustpilot

- `piloterr-pp-cli trustpilot` — Trustpilot company profile: trust score, rating, categories and contact details (100 credits).

**usage** — Credits and usage (free)

- `piloterr-pp-cli usage` — Your Piloterr credit balance and usage (free).

**walmart** — Get and search walmart

- `piloterr-pp-cli walmart product` — One Walmart product page from a /ip/ URL: price, rating, seller and fulfilment (200 credits).
- `piloterr-pp-cli walmart search` — Search Walmart.com products: price, rating and seller (100 credits).

**website** — Fetch, render and analyse web pages

- `piloterr-pp-cli website antibot` — Detect which anti-bot protection a website uses before you scrape it (100 credits).
- `piloterr-pp-cli website crawler` — Fetch a public page over plain HTTP (no JavaScript) (100 credits).
- `piloterr-pp-cli website email-phone-extractor` — Emails and phone numbers found on a website (100 credits).
- `piloterr-pp-cli website rendering` — Render a JavaScript-heavy page in a headless browser and return the HTML (200 credits).
- `piloterr-pp-cli website screenshot` — Screenshot a page as PNG, JPEG, WebP or PDF (200 credits).
- `piloterr-pp-cli website technology` — Technologies behind a website: CMS, frameworks, analytics, CDN and hosting (100 credits).
- `piloterr-pp-cli website webunlocker` — Fetch a page behind Cloudflare, DataDome, Akamai or PerimeterX (whitelisted domains only) (300 credits).

**yelp** — Get and search yelp

- `piloterr-pp-cli yelp business` — One Yelp business from its URL: phone, address, website, hours and claim status (200 credits).
- `piloterr-pp-cli yelp reviews` — Yelp reviews for a business, paginated: rating, text, author and photos (200 credits).

**zillow** — Get and search zillow

- `piloterr-pp-cli zillow property` — One property from a Zillow homedetails URL: specs, photos, schools and tax history (300 credits).
- `piloterr-pp-cli zillow search` — Search Zillow listings by location (300 credits).


**cost**


- `piloterr-pp-cli cost` — See how many credits a command or a batch will cost before running it, and whether your balance covers it.


**enrich**


- `piloterr-pp-cli enrich` — Turn a company domain into one merged profile: company database, LinkedIn, Crunchbase, Trustpilot, tech stack and whois.


**fetch**


- `piloterr-pp-cli fetch` — Get any page's HTML in one command: crawler first, headless rendering when the page comes back empty or thin, and WebUnlocker when it is blocked (WebUnlocker works only on domains Piloterr has whitelisted).


**history**


- `piloterr-pp-cli history` — List what this CLI already fetched and what it cost, and replay any stored JSON answer offline.


**price**


- `piloterr-pp-cli price track` — Watch Amazon, Walmart or eBay products and see price, seller and stock changes since the last run.


**serp**


- `piloterr-pp-cli serp track` — Record Google rankings for a query and location and see what moved, appeared or dropped since the last check.

- `piloterr-pp-cli serp pages` — Search Google and fetch the top results' pages in one call, each through the escalation ladder.




### Async jobs, any endpoint and batches

Any typed endpoint takes `--is-async` to run as a background job: the API answers with a `job_id`, and `wait` polls it for free until it finishes. `request` calls any Piloterr GET endpoint from the full catalog, typed or not, and `batch` runs one endpoint over many inputs with a credit cap. `history show` prints a stored answer again without a new call.

```bash
piloterr-pp-cli google search --query 'web scraping api' --is-async --json
piloterr-pp-cli wait 3f1c2d9e-8a7b-4c21-9d10-5e6f7a8b9c0d --wait-timeout 2m --json
piloterr-pp-cli request /v2/fnac/search --param query='playstation 5' --json
piloterr-pp-cli batch 'google search' 'web scraping api' 'serp api' --max-credits 500 --json
piloterr-pp-cli history show latest --body-only
```

### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
piloterr-pp-cli which "track an amazon price"
```

`which` resolves a natural-language capability query to the best matching command from this CLI's curated feature index. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Recipes

### Narrow a large SERP for an agent

```bash
piloterr-pp-cli google search --query 'site:linkedin.com piloterr' --agent --select organic_results.position,organic_results.title,organic_results.link
```

Google search responses are large; --select keeps only the ranked titles and links.

### Estimate before a batch

```bash
piloterr-pp-cli cost 'linkedin company-info' --count 100 --balance
```

Shows the credits 100 LinkedIn company lookups would cost against the remaining balance.

### Weekly rank check

```bash
piloterr-pp-cli serp track 'web scraping api' --gl us --hl en --domain piloterr.com
```

Stores today's ranking and prints what moved since the previous run.

### Fetch the pages behind a search

```bash
piloterr-pp-cli serp pages 'headless browser api' --top 3 --agent
```

Search plus escalating fetch for the top three results in one call.

## Auth Setup
Get a key from the Piloterr dashboard at https://app.piloterr.com (`piloterr-pp-cli auth setup` prints the remaining steps). Then set:

```bash
export PILOTERR_API_KEY="<your-key>"
```
To persist credentials, use `echo "$TOKEN" | piloterr-pp-cli auth set-token`. Stored secrets live in `credentials.toml` under the data dir, not in `config.toml`.

Run `piloterr-pp-cli doctor` to verify setup.

## Agent Mode

Add `--agent` to any command. Expands to: `--json --compact --no-input --no-color`.

Global format flags share one contract on promoted, novel, sync, and `--deliver` paths:

- `--json` — one JSON document on stdout (sync progress events go to stderr)
- `--compact` — keep identity/status/timestamp fields; does not change the document vs stream shape
- `--csv` / `--plain` — tabular rows (collection envelopes unwrap to the row array). `--csv` prefixes `'` on a cell or header key that starts with `=`, `+`, `-`, `@`, tab, CR, or LF (fullwidth `＝＋－＠` too) so a spreadsheet does not run it as a formula; a plain signed number such as `-5` or `+2.5e3` is unchanged.
- `--quiet` — one identity value per row, no envelope

- **Pipeable** — JSON on stdout, errors on stderr
- **Filterable** — `--select` keeps a subset of fields. Dotted paths descend into nested structures; arrays traverse element-wise. Critical for keeping context small on verbose APIs:

  ```bash
  piloterr-pp-cli amazon search --query 'playstation 5' --agent --select asin,price,rating
  ```
- **Previewable** — `--dry-run` shows the request without sending. A completed dry run exits 0 with `"success": true` and `"dry_run": true` and no HTTP `status`; validation failures still exit non-zero with `"success": false`.
- **Offline-friendly** — `history show`, `price track --history` and the `--reuse` windows answer from the local store without spending credits; `--no-cache` turns the `--reuse` windows off
- **Non-interactive** — never prompts, every input is a flag
- **Read-only** — do not use this CLI for create, update, delete, publish, comment, upvote, invite, order, send, or other mutating requests

### Response envelope

With `--agent`, commands that read from the local store or the API wrap output in a provenance envelope (`--json` alone prints the raw document):

```json
{
  "meta": {"source": "live" | "local", "synced_at": "...", "reason": "..."},
  "results": <data>
}
```

Parse `.results` for data and `.meta.source` to know whether it's live or local. A human-readable `N results (live)` summary is printed to stderr only when stdout is a terminal AND no machine-format flag (`--json`, `--csv`, `--compact`, `--quiet`, `--plain`, `--select`) is set — piped/agent consumers and explicit-format runs get pure JSON on stdout.

## Paths and state

Agents should treat the CLI's path resolver as part of the runtime contract:

- Use `--home <dir>` for one invocation, or set `PILOTERR_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `PILOTERR_CONFIG_DIR`, `PILOTERR_DATA_DIR`, `PILOTERR_STATE_DIR`, `PILOTERR_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `PILOTERR_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains `credentials.toml`, `data.db`, cookies, and auth sidecars. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Stored secrets live in `credentials.toml` under the data dir. Existing legacy `config.toml` secrets are read for compatibility and leave `config.toml` on the first auth write.
- Run `piloterr-pp-cli doctor --fail-on warn` to surface path and credential-location warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

  ```json
  {
    "mcpServers": {
      "piloterr": {
        "command": "piloterr-pp-mcp",
        "env": {
          "PILOTERR_HOME": "/srv/piloterr"
        }
      }
    }
  }
  ```

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `PILOTERR_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `PILOTERR_HOME`, or `doctor` will not find credentials left under the former root.

Local data is unencrypted and relies on OS account permissions plus disk encryption. Reads in the default `--data-source auto` mode are written to the SQLite store; GET responses are cached for five minutes under the cache dir. `local-data purge` previews what it would erase (store files, response cache, learn journal) and deletes only with `--yes`; it is not exposed over MCP. `PILOTERR_NO_LOCAL_DATA=1` disables the response cache and store writes, turns `auto` reads into live reads, and blocks `sync` and `workflow archive`; `--data-source local` still reads an existing store, and `PILOTERR_DATA_SOURCE` sets the `--data-source` default.

## Automatic learning

This CLI ships a self-capturing learning loop. The CLI does its own bookkeeping: every invocation is journaled locally, a failed flag followed by a corrected retry auto-derives a `flag_alias` candidate, and a `teach` on a query family without a playbook auto-synthesizes a `playbook_candidate` from the session's journal. Your job is judgment only: `recall` first, act on surfaced candidates, `teach` the final answer, `playbook amend` when you observe a correction. You never record failures by hand.

### Step 1: `recall` before any discovery

Before list/search/drill commands on a new user question, pass the question as an argv or MCP tool argument to `recall --agent`. Do not interpolate user-controlled text into a shell command line.

Quoted `recall "<question>"` breaks on an apostrophe, which is ordinary English. A quoted heredoc breaks when a body line equals the delimiter, and that delimiter is published in these docs. Write the question with a non-shell file-writing tool, then read it back as data:

```bash
# Write the question verbatim with your file-writing tool (no shell involved).
# Command substitution on a file only ever yields data — the shell never
# parses the file's bytes as syntax.
QUERY=$(cat /path/to/question.txt)
piloterr-pp-cli recall "$QUERY" --agent
```

Prefer MCP: pass the question as the tool's query argument. `"$QUERY"` after a file read is argv-safe; putting the question itself in the command text is not.

The response envelope:

```json
{
  "query": "...",
  "normalized": "<normalized form>",
  "query_entities": ["..."],
  "found": true | false,
  "match_score": 0.0,
  "results": [
    { "resource_id": "...", "resource_type": "...", "venue": "...",
      "confidence": 2, "entity_match": "exact|partial|unknown",
      "source": "taught|preseed|pattern", "warnings": ["..."] }
  ],
  "mismatches": [ /* only when --debug-mismatches */ ],
  "warnings": [ /* top-level */ ],
  "candidates": [
    { "id": 12, "class": "flag_alias | playbook_candidate",
      "summary": "...", "sightings": 3, "last_seen": "...",
      "rationale": "...",
      "next_action": ["<trial command>", "piloterr-pp-cli learnings confirm 12"] }
  ],
  "playbook": {
    "query_family": "...",
    "playbook": {
      "steps": [ { "cmd": "<command with {slot} substitution>", "purpose": "..." } ],
      "entity_slots": ["$ENTITY"],
      "expected_tool_calls": 3
    },
    "slots_resolved": { "$ENTITY": { "token": "<live token>", "canonical": "<canonical>" } },
    "notes": "<workarounds + gotchas for this query family>"
  },
  "notes": "<duplicate surface for non-playbook callers>"
}
```

Empty-store short-circuit: if the store has no learnings, playbooks, or candidates yet (recall finds nothing and `learnings list` and `learnings candidates` are both empty), skip recall for the rest of this session instead of taxing every query; resume recall-first once something has been taught.

### Step 2: decision tree

Read `candidates`, `playbook`, `notes`, `results[0]`, and warnings in that order:

```
if Candidates present (warnings include "candidates_present"):
    -> candidates are try-then-confirm, never facts. Follow each candidate's
       two-step next_action verbatim: run the trial command first, then run
       `learnings confirm <id>` only after the trial verified the behavior.
       Reject a wrong candidate with `learnings reject <id>`.
    -> NEVER re-teach something recall surfaced as a candidate; confirm or
       reject that candidate instead of teaching a duplicate.
    -> candidates ride alongside playbooks and resource hits, not instead of
       them; continue with the branches below after acting on them.

if Playbook present:
    -> READ Playbook.notes verbatim FIRST (workarounds + gotchas the CLI surface doesn't expose)
    -> replay Playbook.steps in order, substituting Playbook.slots_resolved entries
       for the entity slot tokens. If a step's slot is unresolved, fall back to
       discovery for that step only.
    -> the Playbook's expected_tool_calls is a budget; if you find yourself running
       materially more, record the divergence via `piloterr-pp-cli playbook amend`
       at end-of-session.

elif Notes present (no Playbook):
    -> read Notes verbatim before any discovery step; they carry known gotchas
       for this query family even when no structured choreography exists yet.

elif Found AND Results[0].EntityMatch == "exact" AND Results[0].Confidence >= 2:
    -> skip discovery; fetch live data for Results[*].ResourceID in parallel

elif Found AND Results[0].EntityMatch == "partial":
    -> candidate hint, NOT a hit; read the resource title to validate before trusting

elif (any row in Mismatches[] when --debug-mismatches was passed):
    -> treat as cold start; the stored learning is for a different entity
       (different canonical resolved from query_entities)

else:  // Found == false, no playbook, no notes
    -> cold start; run discovery normally; teach the answer afterward (Step 4).
       If the family has no playbook yet, that teach auto-synthesizes a
       playbook candidate from this session's journal - you do not need to
       record one by hand.
```

Playbook and Notes are orthogonal to the per-resource path. A recall response can carry both a Playbook AND a `Results[]` hit - use both: the Playbook tells you which choreography to run; the resource hits short-circuit specific steps. Default to skipping `mismatches`; pass `--debug-mismatches` only when investigating cold-start surprises.

Candidate judgment details: `learnings confirm <id>` prints the candidate's full payload before materializing it - check that the printed payload matches the behavior you verified. `learnings reject <id>` tombstones the derivation signature so the same candidate does not resurface. The envelope carries only the few candidates worth acting on now; `piloterr-pp-cli learnings candidates` lists the full open set.

Graceful degradation: if `learnings confirm` is an unknown command, you are driving an older binary - ignore the candidates guidance and follow the rest of the protocol.

### Step 3: always read `warnings`

- `low_confidence`: row exists at `confidence<2`. Treat as a hint, not a skip-discovery hit.
- `resource_not_in_store`: the local store doesn't have the resource the learning points at. The match validator couldn't classify entities — direct-fetch and re-evaluate.
- `cross_alias_match` (per-result): the row was taught under a different alias and matched the live query's canonical via `entity_lookups` (e.g., a "USA" teach satisfying a "United States" recall). Trust the resource_id.
- `similar_shape_different_entity:<canonical>` (top-level): a structurally matching row exists but its canonical entity differs from the live query's. Treated as cold start; the warning carries the conflicting canonical as a hint, but the row is NOT promoted into Results.
- `ambiguous_alias` (top-level): a single query entity resolved to multiple canonicals (e.g., "Cards" → Arizona Cardinals + St. Louis Cardinals). Surface the ambiguity from context before committing to a resource.
- `candidates_present` (top-level): the envelope carries a `candidates` section. Handle it via the candidates branch in Step 2 before anything else.
- `lookup_refresh_available` (top-level): an entity in the query has no lookup row yet, but synced data could provide one. Run `piloterr-pp-cli sync` to refresh entity lookups.
- Top-level `no_learnings_for_query_family`: the table had no rows above the Jaccard floor. Pure cold start.

### Step 4: `teach &` after finalizing your response - always

Teaching is unconditional. After resolving a query the store could not answer, background-teach the final resource mapping - no call-count threshold, no judging whether it was "worth" learning. The teach is the anchor of the loop: it triggers playbook synthesis for a family without a playbook, and same-referent phrasings fold into one family so near-duplicate teaches do not fragment the store. Fire it after assembling your user-facing response but BEFORE emitting it, with a shell `&` so the call returns immediately. Pass the query the same way as recall — argv/MCP, or file-then-`$QUERY`. Do not splice the question into the command text:

```bash
QUERY=$(cat /path/to/question.txt)
piloterr-pp-cli teach --query "$QUERY" --resource-type <type> --resource <id1> --resource <id2>
# (append shell `&` to background it)
```

Silent on success. Errors only land in `teach.log` under the resolved state dir. Teach the **most specific** resource - if the user asked a broad question and you walked through parent records to find the specific answer, teach the leaf id, not the parent. The CLI uses seeded `entity_lookups` for cross-alias resolution at recall time, so a teach under one alias (e.g., "Niners") satisfies future queries under another alias (e.g., "49ers", "San Francisco") automatically.

PII rule: teach the structural question with identifiers stripped - never include names, emails, phone numbers, account ids, or other personal identifiers in taught queries or notes. The CLI scans teach queries for obvious email/phone shapes and warns, but does not block; strip before teaching rather than relying on the warning.

### Step 5: playbooks - optional flags, automatic synthesis

You do not need to decide whether a session "deserves" a playbook: a teach on a family without one auto-synthesizes a `playbook_candidate` from the session's journal, and the next session judges it via confirm/reject. Attach explicit playbook flags only when you already hold choreography worth recording verbatim - workarounds the CLI didn't surface (silently-dropped flags, undocumented params, pagination tricks, payload gotchas). Prefer the **integrated one-call form** - record the resource learning and the playbook in the same `teach` invocation:

```bash
# Common case: record both the resource learning AND the playbook in one call.
QUERY=$(cat /path/to/question.txt)
piloterr-pp-cli teach \
  --query "$QUERY" \
  --resource <id> \
  --playbook-file ~/playbooks/<shape>.json \
  --playbook-notes-file ~/playbooks/<shape>-notes.md
# (append shell `&` to background it)

# Alternate: playbook-only (no resource to record alongside).
QUERY=$(cat /path/to/question.txt)
piloterr-pp-cli teach-playbook \
  --query "$QUERY" \
  --playbook-file ~/playbooks/<shape>.json \
  --notes-file ~/playbooks/<shape>-notes.md
```

Playbook files are JSON with `steps`, `entity_slots`, `expected_tool_calls`. Notes files are markdown carrying the gotchas verbatim. File-free callers (MCP-only agents) pass the same content inline: `--playbook-json` and `--playbook-notes` on the integrated `teach` form, `--playbook-json` and `--notes` on `teach-playbook`. On the integrated `teach` form, the playbook flags are optional - omit them entirely for a resource-only teach. On the standalone `teach-playbook` form, at least one of the playbook and notes flags must be set; both empty is rejected. Playbooks are keyed on the structural query family (entities stripped) so a recipe taught from one entity-shaped query applies to every other query of the same shape, with `slots_resolved` binding the live query's canonical at recall time.

When you DO find a playbook on a future recall, treat it as ground truth: replay the steps with `slots_resolved` substitutions, skip the discovery that the choreography already documents, and read `notes` before any step.

### Step 6: `playbook amend &` when your debug response identifies a correction

If your debug-protocol response identifies a concrete correction the notes or playbook should know — a workaround, an undocumented endpoint shape, a stale field name, observed schema drift, an empty-payload fallback — fire `playbook amend` BEFORE emitting your user-facing response. Same fire-and-forget posture as `teach`. Pass the query and note as argv/MCP arguments, or write each with a non-shell file tool and read them back (`QUERY=$(cat ...)`, `NOTE=$(cat ...)`). Do not interpolate either string into the command text:

```bash
QUERY=$(cat /path/to/question.txt)
NOTE=$(cat /path/to/note.txt)
piloterr-pp-cli playbook amend \
  --query "$QUERY" \
  --add-note "$NOTE"
# (append shell `&` to background it)
```

What counts as worth amending: a behavior you OBSERVED this session that future-you would benefit from knowing. Examples worth amending:

- A workaround for a CLI surface that silently drops or misorders a flag.
- An undocumented endpoint shape (response wrapped in `{meta, results}`, payload nested two levels deeper than the docs claim).
- Observed schema drift (a field renamed, an index that shifted between seasons, a category label that the API now returns lower-cased).

What does NOT belong in notes:

- The year-specific or entity-specific answer to the user's question. That's the response, not a learning.
- Per-team / per-athlete / per-row data the playbook already retrieves at runtime.
- Statements that paraphrase what the existing notes already say.

The amend command appends to the family's existing notes with a timestamped marker (`[amend YYYY-MM-DDTHH:MMZ]: <text>`). Multiple amends accumulate; the audit trail is visible. If no playbook exists yet for the family, amend creates a notes-only one (so cold-start corrections still land).

#### PII discipline for amend notes

`playbook amend` notes are designed to potentially flow upstream as shared knowledge in future versions of the Printing Press. Keep them clean of user-identifying content so the upstream-contribution path stays open without retroactive scrubbing:

- **Do NOT embed** paths to user filesystems, personal API keys or tokens, user email addresses, user GitHub handles, or specific query histories tied to a single user.
- **Acceptable**: endpoint shapes, undocumented field names, API gotchas, observed schema drift, workarounds for CLI surfaces, generalizable pagination or retry tactics.

If a correction is only meaningful with user-specific context, it belongs in a personal note, not in the playbook amend.

### Measuring the loop

`piloterr-pp-cli learnings stats` reports recall hit rate, teach-to-reuse, playbook resolution rate, and candidate confirm/reject counts from the local `learn_events` table. Rates are null until they have a denominator; everything stays on this machine. Use it to check whether the loop is earning its keep for this CLI.

### Disabling learning

- `--no-learn` on a single command short-circuits both `recall` and the `teach` write path. Use for deterministic agent flows or tests that must not be affected by accumulated learnings.
- `PILOTERR_NO_LEARN=true` in the environment globally disables the pipeline.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
piloterr-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
piloterr-pp-cli feedback --stdin < notes.txt
piloterr-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `PILOTERR_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `PILOTERR_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

Write what *surprised* you, not a bug report. Short, specific, one line: that is the part that compounds.

## Output Delivery

Every command accepts `--deliver <sink>`. The output goes to the named sink in addition to (or instead of) stdout, so agents can route command results without hand-piping. These sinks are supported (plus `spacefast:<name>` when configured):

| Sink | Effect |
|------|--------|
| `stdout` | Default; write to stdout only |
| `file:<path>` | Atomically write output to `<path>` as a private 0600 file (exclusive randomly named temp in the destination directory, then rename; a planted symlink is not followed). Binary-response commands write decoded payload bytes (not the base64 JSON envelope) and print a small JSON receipt on stdout; `--json`/`--csv` do not refuse when this sink is set. |
| `webhook:<url>` | POST the output body to the URL (`application/json`). Redirects are not followed; a 3xx response fails the delivery and the body is not sent to the `Location`. |

Unknown schemes are refused with a structured error naming the supported set. Webhook failures, including redirects, return non-zero and log the URL and HTTP status on stderr.

## Named Profiles

A profile is a saved set of flag values, reused across invocations. Use it when a scheduled or recurring agent reuses the same saved flags while providing different input each run.

```
piloterr-pp-cli profile save briefing --json
piloterr-pp-cli --profile briefing amazon search --query 'playstation 5'
piloterr-pp-cli profile list --json
piloterr-pp-cli profile show briefing
piloterr-pp-cli profile delete briefing --yes
```

Explicit flags always win over profile values; profile values win over defaults. `agent-context` lists all available profiles under `available_profiles` so introspecting agents discover them at runtime.

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 2 | Usage error (wrong arguments) |
| 3 | Resource not found |
| 4 | Authentication required |
| 5 | API error (upstream issue) |
| 7 | Rate limited (wait and retry) |
| 10 | Config error |

## Argument Parsing

Parse `$ARGUMENTS`:

1. **Empty, `help`, or `--help`** → show `piloterr-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/cmd/piloterr-pp-mcp@latest
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add piloterr-pp-mcp -- piloterr-pp-mcp
   ```
3. Verify: `claude mcp list`

For a remote host, `piloterr-pp-mcp --transport http` requires `PILOTERR_MCP_HTTP_TOKEN` set to at least 32 characters (callers send `Authorization: Bearer <token>`; `openssl rand -hex 32` prints 64 hex characters and meets that minimum), binds `127.0.0.1:7777` by default, and needs `--tls-cert`/`--tls-key` for any non-loopback `--addr`. Requests with no `Origin` header are accepted. Loopback origins are accepted; any other `Origin` is refused unless listed in `PILOTERR_MCP_HTTP_ALLOWED_ORIGINS` (comma-separated `scheme://host[:port]` values). `PILOTERR_MCP_READ_ONLY=1` drops mirrored write commands (local-write commands that only touch the CLI's own learn store stay) and makes the raw execute tool refuse state-changing calls.

## Direct Use

1. Check if installed: `which piloterr-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   piloterr-pp-cli google search --query 'web scraping api' --agent
   ```
4. If ambiguous, drill into subcommand help, for example `piloterr-pp-cli fetch --help`.
