# Rijksmuseum CLI

**Search the Rijksmuseum collection and get readable rows, images, makers, and citations, with no API key.**

The keyless Rijksmuseum data services return bare Linked Data IDs and deeply nested Linked Art JSON-LD. This CLI resolves them into flat rows with collection rows, lists an artist's works with maker works, finds large public-domain images with collection wallpapers, and counts objects by decade with collection histogram.

## Install

The recommended path installs both the `rijksmuseum-pp-cli` binary and the `pp-rijksmuseum` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install rijksmuseum
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install rijksmuseum --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install rijksmuseum --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install rijksmuseum --agent claude-code
npx -y @mvanhorn/printing-press-library install rijksmuseum --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/rijksmuseum/cmd/rijksmuseum-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/rijksmuseum-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install rijksmuseum --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-rijksmuseum --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-rijksmuseum --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install rijksmuseum --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/rijksmuseum-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/rijksmuseum/cmd/rijksmuseum-pp-cli@latest
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/rijksmuseum/cmd/rijksmuseum-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "rijksmuseum": {
      "command": "rijksmuseum-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`rijksmuseum-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `RIJKSMUSEUM_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `RIJKSMUSEUM_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export RIJKSMUSEUM_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
rijksmuseum-pp-mcp --transport http
```

Set `RIJKSMUSEUM_MCP_READ_ONLY=1` (exactly `1`) to leave only the tools marked read-only. Everything else is dropped, including the learning commands (`teach`, `teach-playbook` and the like) that write this CLI's own learn store, and the raw execute tool refuses state-changing calls.

## Authentication

No authentication. The new Rijksmuseum data services at data.rijksmuseum.nl are open and keyless; the legacy keyed API is not used.

## Quick Start

```bash
# Check configuration without touching the network
rijksmuseum-pp-cli doctor --dry-run

# Resolve The Night Watch by object number into a flat summary
rijksmuseum-pp-cli object get SK-C-5

# Search and hydrate results into readable rows
rijksmuseum-pp-cli collection rows --creator Vermeer --type painting --limit 5

# Get a sized IIIF image URL
rijksmuseum-pp-cli object image SK-C-5 --width 1200

# List works by Rembrandt van Rijn, sorted by date
rijksmuseum-pp-cli maker works 2103429 --limit 5

```

## Unique Features

### Readable collection data
- **`collection rows`** — Search the collection with any filter and get readable rows (object number, title, maker, date, image URL, rights) instead of bare IDs.

  _Reach for this whenever an agent needs to read search results, since the raw search only returns IDs._

  ```bash
  rijksmuseum-pp-cli collection rows --creator Rembrandt --type painting --limit 5 --agent
  ```
- **`maker works`** — List a maker's works in the collection with life dates in the header, sorted by date within the returned page.

  _Use it to answer what the Rijksmuseum holds by one artist without paging and resolving IDs by hand._

  ```bash
  rijksmuseum-pp-cli maker works 2103429 --limit 5 --agent
  ```
- **`object cite`** — Print a Chicago, MLA, or BibTeX citation for any object with maker, title, date, medium, and permalink.

  _Use it when writing about an artwork and a correct reference is needed._

  ```bash
  rijksmuseum-pp-cli object cite SK-C-5 --style chicago
  ```

### Images
- **`collection wallpapers`** — Find public-domain images that meet a minimum pixel size and orientation, and optionally download them.

  _Use it when the task needs images that are actually big enough and correctly oriented._

  ```bash
  rijksmuseum-pp-cli collection wallpapers --creator Ruisdael --type painting --min-width 3000 --orientation landscape --limit 5 --agent
  ```

### Collection analysis
- **`collection histogram`** — Count objects per decade, century, or per value of type, material, or technique for any filter.

  _Use it to size or scope a slice of the collection before pulling rows._

  ```bash
  rijksmuseum-pp-cli collection histogram --creator Rembrandt --by decade --from 1620 --to 1670 --agent
  ```
- **`object related`** — Find objects that share a maker or a curated set with a given object, tagged with why they match.

  _Use it to expand from one seed artwork to its neighbours in the collection._

  ```bash
  rijksmuseum-pp-cli object related SK-C-5 --by maker --limit 10 --agent
  ```

## Recipes

### Vermeer paintings as compact JSON

```bash
rijksmuseum-pp-cli collection rows --creator Vermeer --type painting --limit 5 --agent --select items.object_number,items.title,items.date,items.image_url
```

Hydrates search results and keeps only the fields an agent needs.

### Rembrandt's output per decade

```bash
rijksmuseum-pp-cli collection histogram --creator Rembrandt --by decade --from 1620 --to 1670
```

One count-only search per decade, no record downloads.

### Wallpapers for a 4K frame

```bash
rijksmuseum-pp-cli collection wallpapers --creator Ruisdael --type painting --min-width 3840 --orientation landscape --limit 5 --out ./frame
```

Filters on real pixel size from IIIF metadata and downloads the matches.

### Cite The Night Watch

```bash
rijksmuseum-pp-cli object cite SK-C-5 --style bibtex
```

Formats maker, title, date, medium and permalink.

## Usage

Run `rijksmuseum-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `RIJKSMUSEUM_CONFIG_DIR`, `RIJKSMUSEUM_DATA_DIR`, `RIJKSMUSEUM_STATE_DIR`, or `RIJKSMUSEUM_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `RIJKSMUSEUM_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export RIJKSMUSEUM_HOME=/srv/rijksmuseum
rijksmuseum-pp-cli doctor
```

Under `RIJKSMUSEUM_HOME=/srv/rijksmuseum`, the four dirs resolve to `/srv/rijksmuseum/config`, `/srv/rijksmuseum/data`, `/srv/rijksmuseum/state`, and `/srv/rijksmuseum/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:RIJKSMUSEUM_HOME = "C:\srv\rijksmuseum"
rijksmuseum-pp-cli doctor
```

Under `$env:RIJKSMUSEUM_HOME = "C:\srv\rijksmuseum"`, the four dirs resolve to `C:\srv\rijksmuseum\config`, `C:\srv\rijksmuseum\data`, `C:\srv\rijksmuseum\state`, and `C:\srv\rijksmuseum\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "rijksmuseum": {
      "command": "rijksmuseum-pp-mcp",
      "env": {
        "RIJKSMUSEUM_HOME": "/srv/rijksmuseum"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `RIJKSMUSEUM_DATA_DIR` overrides an explicit `--home` for that kind. Use `RIJKSMUSEUM_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `RIJKSMUSEUM_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `rijksmuseum-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `rijksmuseum-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `rijksmuseum-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `RIJKSMUSEUM_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), and nothing new is written to the store. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `RIJKSMUSEUM_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### collection

Search the Rijksmuseum museum collection (Linked Art Search)

- **`rijksmuseum-pp-cli collection`** - Search collection objects by characteristics. Returns up to 100 Linked Data IDs per page with a next pageToken. Dutch or English terms work; matches are partial keywords.

### entity

Resolve any Rijksmuseum Linked Data ID (object, person, place, concept, set, visual item) to Linked Art JSON-LD

- **`rijksmuseum-pp-cli entity <id>`** - Resolve a Rijksmuseum Linked Data ID (the number at the end of an id.rijksmuseum.nl PID) to its Linked Art JSON-LD record


### collection


- **`rijksmuseum-pp-cli collection rows`** - Search the collection with any filter and get readable rows (object number, title, maker, date, image URL, rights) instead of bare IDs.

- **`rijksmuseum-pp-cli collection wallpapers`** - Find public-domain images that meet a minimum pixel size and orientation, and optionally download them.

- **`rijksmuseum-pp-cli collection histogram`** - Count objects per decade, century, or per value of type, material, or technique for any filter.


### maker


- **`rijksmuseum-pp-cli maker works`** - List a maker's works in the collection with life dates in the header, sorted by date within the returned page.


### object


- **`rijksmuseum-pp-cli object cite`** - Print a Chicago, MLA, or BibTeX citation for any object with maker, title, date, medium, and permalink.

- **`rijksmuseum-pp-cli object related`** - Find objects that share a maker or a curated set with a given object, tagged with why they match.




### object (resolvers)

- **`rijksmuseum-pp-cli object get <SK-C-5|id>`** - Resolve an object number or numeric ID to a flat summary (title, makers, date, materials, dimensions, image, rights); `--raw` returns the Linked Art JSON-LD.
- **`rijksmuseum-pp-cli object image <SK-C-5|id>`** - Print the IIIF image URL at `--width`, or save it with `--out`.

### maker (resolver)

- **`rijksmuseum-pp-cli maker get <id>`** - Resolve a person ID to name, life dates, and authority IDs (ULAN, VIAF, Wikidata, RKD).

### workflow

- **`rijksmuseum-pp-cli workflow status`** - Show local store and learning-loop status.

### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`rijksmuseum-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`rijksmuseum-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`rijksmuseum-pp-cli learnings list`** - Inspect taught rows
- **`rijksmuseum-pp-cli learnings forget <query>`** - Undo a teach
- **`rijksmuseum-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`rijksmuseum-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`rijksmuseum-pp-cli teach-pattern`** - Install a query/resource template up front
- **`rijksmuseum-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `RIJKSMUSEUM_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `rijksmuseum-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
rijksmuseum-pp-cli collection

# JSON for scripting and agents
rijksmuseum-pp-cli collection --json
# Filter to specific fields
rijksmuseum-pp-cli collection --json --select id,type,partOf

# Dry run — show the request without sending
rijksmuseum-pp-cli collection --dry-run

# Agent mode — JSON + compact + no prompts in one flag
rijksmuseum-pp-cli collection --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - with `--data-source auto` (default) reads are saved to a local SQLite store and `--data-source local` reads it back offline
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
rijksmuseum-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `rijksmuseum-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/rijksmuseum-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\rijksmuseum-pp-cli\config.toml` on Windows; `--home`, `RIJKSMUSEUM_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `RIJKSMUSEUM_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `RIJKSMUSEUM_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run `rijksmuseum-pp-cli collection rows --object-number <number>` to confirm the object number, or `which` to find the right command

### API-specific
- **A title search returns 0 results** — Titles are matched as keywords on the actual titles; try the Dutch title or separate words, e.g. --title Nachtwacht instead of nightwatch
- **collection rows is slow for large limits** — Each row needs one resolver call; lower --limit or raise --concurrency (default 6)
- **No image URL for an object** — Not every object is digitised; add --image-available true to the search

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**rijksmuseum-mcp**](https://github.com/r-huijts/rijksmuseum-mcp) — TypeScript (72 stars)
- [**rijksmuseum-mcp-plus**](https://github.com/kintopp/rijksmuseum-mcp-plus) — Python (20 stars)

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
