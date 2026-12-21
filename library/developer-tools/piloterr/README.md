# Piloterr CLI

**Piloterr's web scraping API from the terminal, plus crawl escalation, one-command domain enrichment, credit estimates and a local cache that stops you paying twice.**

Typed commands for Google search, website crawling, rendering, unblocking and screenshots, and structured data from Amazon, LinkedIn, Crunchbase, Trustpilot, Zillow and more. On top: fetch escalates from the crawler to rendering to WebUnlocker only when needed, enrich merges a domain's company data from several sources, and serp track and price track keep snapshots so you see what changed.

## Install

The recommended path installs both the `piloterr-pp-cli` binary and the `pp-piloterr` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install piloterr
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install piloterr --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install piloterr --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install piloterr --agent claude-code
npx -y @mvanhorn/printing-press-library install piloterr --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/cmd/piloterr-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/piloterr-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install piloterr --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-piloterr --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-piloterr --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install piloterr --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/piloterr-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `PILOTERR_API_KEY` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/piloterr/cmd/piloterr-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "piloterr": {
      "command": "piloterr-pp-mcp",
      "env": {
        "PILOTERR_API_KEY": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`piloterr-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `PILOTERR_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `PILOTERR_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export PILOTERR_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
piloterr-pp-mcp --transport http
```

Set `PILOTERR_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

Every API call needs a Piloterr API key, sent in the `x-api-key` header. Copy the key from your Piloterr dashboard at https://app.piloterr.com, then either export it:

```bash
export PILOTERR_API_KEY="<your-key>"
```

or store it once (read from stdin, so it stays out of shell history and process arguments):

```bash
echo "$PILOTERR_API_KEY" | piloterr-pp-cli auth set-token
```

Stored keys live in `credentials.toml` under the data directory. `piloterr-pp-cli auth status` shows where the active key comes from without printing it, `piloterr-pp-cli auth logout` removes the stored key, and `piloterr-pp-cli usage` is a free call that confirms the key works.

## Quick Start

```bash
# Check the install, config and key without spending credits
piloterr-pp-cli doctor

# Free call: confirms the key works and shows the remaining credits
piloterr-pp-cli usage --select credits,renewal_date

# One-credit Google search, narrowed to titles and links
piloterr-pp-cli google search --query 'best electric cars 2024' --gl us --select organic_results.title,organic_results.link

# Get a page's HTML with automatic escalation
piloterr-pp-cli fetch https://example.com --start auto

# Merge company data for a domain
piloterr-pp-cli enrich guideflow.com --sources company,linkedin

```

## Unique Features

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

## Usage

Run `piloterr-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `PILOTERR_CONFIG_DIR`, `PILOTERR_DATA_DIR`, `PILOTERR_STATE_DIR`, or `PILOTERR_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `PILOTERR_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export PILOTERR_HOME=/srv/piloterr
piloterr-pp-cli doctor
```

Under `PILOTERR_HOME=/srv/piloterr`, the four dirs resolve to `/srv/piloterr/config`, `/srv/piloterr/data`, `/srv/piloterr/state`, and `/srv/piloterr/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:PILOTERR_HOME = "C:\srv\piloterr"
piloterr-pp-cli doctor
```

Under `$env:PILOTERR_HOME = "C:\srv\piloterr"`, the four dirs resolve to `C:\srv\piloterr\config`, `C:\srv\piloterr\data`, `C:\srv\piloterr\state`, and `C:\srv\piloterr\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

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

Precedence matters in fleets: an ambient per-kind variable such as `PILOTERR_DATA_DIR` overrides an explicit `--home` for that kind. Use `PILOTERR_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `PILOTERR_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `piloterr-pp-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `piloterr-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `piloterr-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `PILOTERR_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `PILOTERR_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### amazon

Get and search amazon

- **`piloterr-pp-cli amazon product`** - One Amazon product by ASIN or URL: title, price, stock, rating and features (100 credits).

**Credit cost:** 100 credits per call
- **`piloterr-pp-cli amazon product-offer`** - Third-party seller offers for one Amazon product, on any Amazon marketplace (100 credits).

**Credit cost:** 100 credits per call
- **`piloterr-pp-cli amazon search`** - Search Amazon products on any marketplace: ASIN, price, rating and position (100 credits).

**Credit cost:** 100 credits per call

### bing

Get and search bing

- **`piloterr-pp-cli bing`** - Bing search results with location, language and pagination (100 credits).

**Credit cost:** 100 credits per call

### company

Get and search company

- **`piloterr-pp-cli company`** - Company data by domain: financials, technologies, social profiles and location (100 credits).

**Credit cost:** 100 credits per call

### crunchbase

Get and search crunchbase

- **`piloterr-pp-cli crunchbase company-info`** - One Crunchbase company profile by URL, slug or domain: funding, investors and headcount (200 credits).

**Credit cost:** 200 credits per call
- **`piloterr-pp-cli crunchbase funding-rounds`** - Funding rounds of a company on Crunchbase: dates, amounts and investors (200 credits).

**Credit cost:** 200 credits per call
- **`piloterr-pp-cli crunchbase people-info`** - One Crunchbase person profile: career history, investments and board seats (200 credits).

**Credit cost:** 200 credits per call

### domain

Get and search domain

- **`piloterr-pp-cli domain`** - WHOIS record for a domain: registration dates, registrar and name servers (100 credits).

**Credit cost:** 100 credits per call

### duckduckgo

Get and search duckduckgo

- **`piloterr-pp-cli duckduckgo`** - DuckDuckGo organic results for a query, by region and language (100 credits).

**Credit cost:** 100 credits per call

### ebay

Get and search ebay

- **`piloterr-pp-cli ebay product`** - One eBay listing by URL or item id: price, seller and availability (300 credits).

**Credit cost:** 300 credits per call
- **`piloterr-pp-cli ebay search`** - Search listings on a supported eBay site: price, seller and pagination (300 credits).

**Credit cost:** 300 credits per call

### glassdoor

Get and search glassdoor

- **`piloterr-pp-cli glassdoor`** - One Glassdoor company profile by URL or employer id (200 credits).

**Credit cost:** 200 credits per call

### google

Get and search google

- **`piloterr-pp-cli google images`** - Google Images results for a query: image URL, source page and size (100 credits).

**Credit cost:** 100 credits per call
- **`piloterr-pp-cli google jobs`** - Job listings from Google Jobs for a query and location (100 credits).

**Credit cost:** 100 credits per call
- **`piloterr-pp-cli google maps`** - Places from Google Maps for a query: address, phone, rating and hours (300 credits).

**Credit cost:** 300 credits per call
- **`piloterr-pp-cli google news`** - Google News articles for a query, filtered by topic, location and language (100 credits).

**Status:** Maintenance

**Credit cost:** 100 credits per call
- **`piloterr-pp-cli google search`** - Google search results: organic listings, knowledge graph and related searches (100 credits).

**Credit cost:** 100 credits per call
- **`piloterr-pp-cli google search-ai`** - Google AI Mode answer for a query: text blocks, references and shopping results (300 credits).

**Credit cost:** 300 credits per call
- **`piloterr-pp-cli google search-autocomplete`** - Google autocomplete suggestions for a query (100 credits).

**Credit cost:** 100 credits per call
- **`piloterr-pp-cli google shopping`** - Google Shopping listings: price, rating, merchant and product id (100 credits).

**Credit cost:** 100 credits per call
- **`piloterr-pp-cli google videos`** - Google Videos results, including YouTube and other video sites (100 credits).

**Credit cost:** 100 credits per call

### linkedin

Get and search linkedin

- **`piloterr-pp-cli linkedin company-info`** - One LinkedIn company by slug, URL, company id or domain: size, industry and headquarters (100 credits).

**Credit cost:** 100 credits per call
- **`piloterr-pp-cli linkedin job-info`** - One LinkedIn job posting: title, company, location and description (100 credits).

**Credit cost:** 100 credits per call
- **`piloterr-pp-cli linkedin job-search`** - Search LinkedIn job postings by keyword and location (100 credits).

**Credit cost:** 100 credits per call
- **`piloterr-pp-cli linkedin post-info`** - One LinkedIn post: text, author, reactions and comments count (100 credits).

**Credit cost:** 100 credits per call
- **`piloterr-pp-cli linkedin profile-info`** - One public LinkedIn profile: headline, experience and education (100 credits).

**Credit cost:** 100 credits per call

### piloterr-jobs

Poll async jobs (free)

- **`piloterr-pp-cli piloterr-jobs <id>`** - Status, progress and result of a job started with --is-async (free).

### realtor

Get and search realtor

- **`piloterr-pp-cli realtor`** - One property from a Realtor.com listing URL: price, specs, photos and history (200 credits).

**Credit cost:** 200 credits per call

### redfin

Get and search redfin

- **`piloterr-pp-cli redfin`** - One for-sale Redfin home; pass the URL from a search, which includes the market id (100 credits).

**Credit cost:** 100 credits per call

### stats

Engine health (free)

- **`piloterr-pp-cli stats`** - Health of an engine or endpoint over the last hour (not scoped to your account) (free).

### trustpilot

Get and search trustpilot

- **`piloterr-pp-cli trustpilot`** - Trustpilot company profile: trust score, rating, categories and contact details (100 credits).

**Credit cost:** 100 credits per call

### usage

Credits and usage (free)

- **`piloterr-pp-cli usage`** - Your Piloterr credit balance and usage (free).

### walmart

Get and search walmart

- **`piloterr-pp-cli walmart product`** - One Walmart product page from a /ip/ URL: price, rating, seller and fulfilment (200 credits).

**Credit cost:** 200 credits per call
- **`piloterr-pp-cli walmart search`** - Search Walmart.com products: price, rating and seller (200 credits).

**Credit cost:** 200 credits per call

### website

Fetch, render and analyse web pages

- **`piloterr-pp-cli website antibot`** - Detect which anti-bot protection a website uses before you scrape it (100 credits).

**Credit cost:** 100 credits per call
- **`piloterr-pp-cli website crawler`** - Fetch a public page over plain HTTP (no JavaScript) (100 credits).

**Credit cost:** 100 credits per call
- **`piloterr-pp-cli website email-phone-extractor`** - Emails and phone numbers found on a website (100 credits).

**Credit cost:** 100 credits per call
- **`piloterr-pp-cli website rendering`** - Render a JavaScript-heavy page in a headless browser and return the HTML (200 credits).

**Credit cost:** 200 credits per call
- **`piloterr-pp-cli website screenshot`** - Screenshot a page as PNG, JPEG, WebP or PDF (200 credits).

**Credit cost:** 200 credits per call
- **`piloterr-pp-cli website technology`** - Technologies behind a website: CMS, frameworks, analytics, CDN and hosting (100 credits).

**Credit cost:** 100 credits per call
- **`piloterr-pp-cli website webunlocker`** - Fetch a page behind Cloudflare, DataDome, Akamai or PerimeterX (whitelisted domains only) (300 credits).

**Credit cost:** 300 credits per call

### yelp

Get and search yelp

- **`piloterr-pp-cli yelp business`** - One Yelp business from its URL: phone, address, website, hours and claim status (200 credits).

**Credit cost:** 200 credits per call
- **`piloterr-pp-cli yelp reviews`** - Yelp reviews for a business, paginated: rating, text, author and photos (200 credits).

**Credit cost:** 200 credits per call

### zillow

Get and search zillow

- **`piloterr-pp-cli zillow property`** - One property from a Zillow homedetails URL: specs, photos, schools and tax history (300 credits).

**Credit cost:** 300 credits per call
- **`piloterr-pp-cli zillow search`** - Search Zillow listings by location (300 credits).

**Credit cost:** 300 credits per call


### cost


- **`piloterr-pp-cli cost`** - See how many credits a command or a batch will cost before running it, and whether your balance covers it.


### enrich


- **`piloterr-pp-cli enrich`** - Turn a company domain into one merged profile: company database, LinkedIn, Crunchbase, Trustpilot, tech stack and whois.


### fetch


- **`piloterr-pp-cli fetch`** - Get any page's HTML in one command: crawler first, headless rendering when the page comes back empty or thin, and WebUnlocker when it is blocked (WebUnlocker works only on domains Piloterr has whitelisted).


### history


- **`piloterr-pp-cli history`** - List what this CLI already fetched and what it cost, and replay any stored JSON answer offline.


### price


- **`piloterr-pp-cli price track`** - Watch Amazon, Walmart or eBay products and see price, seller and stock changes since the last run.


### serp


- **`piloterr-pp-cli serp track`** - Record Google rankings for a query and location and see what moved, appeared or dropped since the last check.

- **`piloterr-pp-cli serp pages`** - Search Google and fetch the top results' pages in one call, each through the escalation ladder.




### Async jobs, any endpoint and batches

Any typed endpoint takes `--is-async` to run as a background job: the API answers with a `job_id`, and `wait` polls it for free until it finishes. `request` calls any Piloterr GET endpoint from the full catalog, typed or not, and `batch` runs one endpoint over many inputs with a credit cap. `history show` prints a stored answer again without a new call.

```bash
piloterr-pp-cli google search --query 'web scraping api' --is-async --json
piloterr-pp-cli wait 3f1c2d9e-8a7b-4c21-9d10-5e6f7a8b9c0d --wait-timeout 2m --json
piloterr-pp-cli request /v2/fnac/search --param query='playstation 5' --json
piloterr-pp-cli batch 'google search' 'web scraping api' 'serp api' --max-credits 500 --json
piloterr-pp-cli history show latest --body-only
```

### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`piloterr-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`piloterr-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`piloterr-pp-cli learnings list`** - Inspect taught rows
- **`piloterr-pp-cli learnings forget <query>`** - Undo a teach
- **`piloterr-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`piloterr-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`piloterr-pp-cli teach-pattern`** - Install a query/resource template up front
- **`piloterr-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `PILOTERR_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `piloterr-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
piloterr-pp-cli amazon search --query 'playstation 5'

# JSON for scripting and agents
piloterr-pp-cli amazon search --query 'playstation 5' --json
# Filter to specific fields
piloterr-pp-cli amazon search --query 'playstation 5' --json --select asin,price,rating

# Dry run — show the request without sending
piloterr-pp-cli amazon search --query 'playstation 5' --dry-run

# Agent mode — JSON + compact + no prompts in one flag
piloterr-pp-cli amazon search --query 'playstation 5' --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - `history show`, `price track --history` and the `--reuse` windows answer from the local store without spending credits; `--no-cache` turns the `--reuse` windows off
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `7` rate limited, `10` config error.

## Health Check

```bash
piloterr-pp-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `piloterr-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/piloterr-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\piloterr-pp-cli\config.toml` on Windows; `--home`, `PILOTERR_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `PILOTERR_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `PILOTERR_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `PILOTERR_API_KEY` | per_call | Yes | Set to your API credential. |
| `PILOTERR_CONFIG` | path | No | Path to the config file, instead of `config.toml` in the config directory. |
| `PILOTERR_HOME` | path | No | Relocates the config, data, state and cache directories under one root (see Paths & environment variables). |
| `PILOTERR_CONFIG_DIR`, `PILOTERR_DATA_DIR`, `PILOTERR_STATE_DIR`, `PILOTERR_CACHE_DIR` | path | No | Relocate one path kind; each wins over `--home` and `PILOTERR_HOME` for that kind. |
| `PILOTERR_BASE_URL` | override | No | Overrides the API base URL (default `https://api.piloterr.com`), for a mock or test server. |
| `PILOTERR_DATA_SOURCE` | default | No | `auto`, `live` or `local`: the `--data-source` default; an explicit flag wins. |
| `PILOTERR_NO_LOCAL_DATA` | switch | No | `1` turns off the local store and response cache (see Local data). |
| `PILOTERR_NO_LEARN` | switch | No | `true`, `1` or `yes` turns off the teach/recall learn loop, like `--no-learn`. |
| `PILOTERR_USER_AGENT` | override | No | User-Agent sent on API requests when no header override sets one. |
| `PILOTERR_MAX_RESPONSE_BYTES` | limit | No | Largest response body read into memory, in bytes (default 134217728, 128 MiB). |
| `PILOTERR_CA_CERT`, `PILOTERR_TLS_SERVER_NAME` | TLS | No | Extra PEM CA bundle and certificate name check, as described above. |
| `PILOTERR_MCP_READ_ONLY`, `PILOTERR_MCP_HTTP_TOKEN`, `PILOTERR_MCP_HTTP_ALLOWED_ORIGINS` | MCP | No | MCP server settings; see Use with Claude Desktop. |
| `PILOTERR_FEEDBACK_ENDPOINT`, `PILOTERR_FEEDBACK_AUTO_SEND` | feedback | No | Where `feedback --send` posts entries, and whether to send without `--send`. Nothing is sent unless the endpoint is set. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `piloterr-pp-cli doctor` reports `agentcookie: detected` and `auth status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `piloterr-pp-cli doctor` to check credentials
- Check where the key comes from without printing it: `piloterr-pp-cli auth status`
**Not found errors (exit code 3)**
- Check the URL, id or slug you passed
- Run `piloterr-pp-cli history --errors` to see the failed calls

### API-specific
- **HTTP 401 with 'Rate limit exceeded'** — Slow down or lower --concurrency on batch; 401 also covers rate limiting on Piloterr
- **HTTP 402 Payment required** — Out of credits: check piloterr-pp-cli usage and top up in the dashboard
- **HTTP 403 on stats** — The stats endpoint is enabled per account; contact Piloterr support to activate it
- **Crawler returns an empty or near-empty page** — Use piloterr-pp-cli fetch <url> --start rendering, or --start auto to escalate automatically

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**piloterr-cli**](https://github.com/piloterr/piloterr-cli) — TypeScript
- [**piloterr-mcp**](https://github.com/piloterr/piloterr-mcp) — TypeScript
- [**piloterr-python**](https://github.com/piloterr/piloterr-python) — Python
- [**piloterr-node**](https://github.com/piloterr/piloterr-node) — TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
