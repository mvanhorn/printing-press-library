# AlphaFold DB CLI

**AlphaFold structure predictions, confidence and versioned file URLs by UniProt accession, plus per-residue confidence regions, PAE block stats and AlphaMissense lookups computed from the published per-residue files.**

Look up every AlphaFold model for an accession (canonical and isoforms), get compact confidence and versioned file URLs, and batch a gene list. regions, pae, missense and hotspots turn the raw per-residue files into answers, and version-check catches model version bumps before a pipeline rerun.

## Install

The recommended path installs both the `alphafold-db-pp-cli` binary and the `pp-alphafold-db` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install alphafold-db
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install alphafold-db --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install alphafold-db --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install alphafold-db --agent claude-code
npx -y @mvanhorn/printing-press-library install alphafold-db --agent claude-code --agent codex
```

### Without Node

If `npx` is not available, install with Go (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`):

```bash
go install github.com/mvanhorn/printing-press-library/library/health/alphafold-db/cmd/alphafold-db-pp-cli@latest
```

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/alphafold-db-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install alphafold-db --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-alphafold-db --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-alphafold-db --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install alphafold-db --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/alphafold-db-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


Install the MCP binary from this CLI's published public-library entry or pre-built release.

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "alphafold-db": {
      "command": "alphafold-db-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`alphafold-db-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `ALPHAFOLD_DB_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `ALPHAFOLD_DB_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export ALPHAFOLD_DB_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
alphafold-db-pp-mcp --transport http
```

Set `ALPHAFOLD_DB_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Confirm the CLI is installed; the API is keyless.
alphafold-db-pp-cli doctor --dry-run

# All models for an accession with mean pLDDT and the mmCIF URL.
alphafold-db-pp-cli prediction Q5VSL9 --agent --select modelEntityId,latestVersion,globalMetricValue,cifUrl

# Mean pLDDT and confidence band fractions per model.
alphafold-db-pp-cli confidence P00520 --agent

# Where along the chain the model is unreliable.
alphafold-db-pp-cli regions P00520 --below 70 --agent

```

## Unique Features

### Confidence you can act on
- **`regions`** — Turn per-residue pLDDT into contiguous low- and high-confidence segments, with ready PyMOL or ChimeraX selections.

  _Use it before trusting or trimming a region of a predicted structure instead of parsing hundreds of per-residue scores._

  ```bash
  alphafold-db-pp-cli regions P00519 --below 70 --agent
  ```
- **`pae`** — Get mean, median and max predicted aligned error between two residue ranges to judge whether two domains are placed reliably.

  _Use it when the question is whether the relative position of two domains can be trusted._

  ```bash
  alphafold-db-pp-cli pae P00520 --between 1-60 --between 240-500 --agent
  ```

### Variant effect
- **`missense`** — Get the AlphaMissense pathogenicity score and class for a substitution, or all substitutions at a position, next to that residue's pLDDT. Human proteins only (AlphaMissense covers the human proteome; use the human UniProt accession).

  _Use it to answer whether a missense variant is predicted pathogenic and whether that residue is well modelled._

  ```bash
  alphafold-db-pp-cli missense P00519 T315I --agent
  ```
- **`hotspots`** — Rank residue positions by mean AlphaMissense pathogenicity, keeping only well-modelled residues. Human proteins only (AlphaMissense covers the human proteome; use the human UniProt accession).

  _Use it to find the structurally confident, likely-pathogenic positions of a whole protein._

  ```bash
  alphafold-db-pp-cli hotspots P00519 --min-plddt 70 --top 10 --agent
  ```

### Pipelines
- **`version-check`** — See which accessions in a set have a newer model version than the one you pinned, and get the version-correct file names.

  _Use it before rerunning a pipeline so stale v4 files and missing models are caught up front._

  ```bash
  alphafold-db-pp-cli version-check P00520 Q5VSL9 --pin 4 --agent
  ```

## Recipes

### Compact model summary

```bash
alphafold-db-pp-cli prediction P00519 --agent --select modelEntityId,latestVersion,globalMetricValue,fractionPlddtVeryHigh,cifUrl
```

Drops the long sequence fields and keeps the confidence and URL fields an agent needs.

### Trim selection for PyMOL

```bash
alphafold-db-pp-cli regions P00519 --below 70 --format pymol
```

Prints a PyMOL selection keeping confidently modelled residues in a terminal; in JSON output the string is in .selection.

### Is this variant pathogenic?

```bash
alphafold-db-pp-cli missense P00519 T315I --agent
```

AlphaMissense score and class for the ABL1 gatekeeper mutation, with the residue pLDDT.

### Catch version bumps

```bash
alphafold-db-pp-cli version-check P00520 Q5VSL9 --pin 4 --agent
```

Flags accessions whose latest model is newer than the pinned version.

### Batch a gene list

```bash
alphafold-db-pp-cli batch P00519 Q5VSL9 P04637 --agent --select results.accession,results.model_id,results.mean_plddt,missing
```

One summary row per accession with missing models listed separately.

### Download the mmCIF and PAE

```bash
alphafold-db-pp-cli download P00519 --kind cif,pae --out ./models
```

Saves the files under their published, versioned names.

## Usage

Run `alphafold-db-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `ALPHAFOLD_DB_CONFIG_DIR`, `ALPHAFOLD_DB_DATA_DIR`, `ALPHAFOLD_DB_STATE_DIR`, or `ALPHAFOLD_DB_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `ALPHAFOLD_DB_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export ALPHAFOLD_DB_HOME=/srv/alphafold-db
alphafold-db-pp-cli doctor
```

Under `ALPHAFOLD_DB_HOME=/srv/alphafold-db`, the four dirs resolve to `/srv/alphafold-db/config`, `/srv/alphafold-db/data`, `/srv/alphafold-db/state`, and `/srv/alphafold-db/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:ALPHAFOLD_DB_HOME = "C:\srv\alphafold-db"
alphafold-db-pp-cli doctor
```

Under `$env:ALPHAFOLD_DB_HOME = "C:\srv\alphafold-db"`, the four dirs resolve to `C:\srv\alphafold-db\config`, `C:\srv\alphafold-db\data`, `C:\srv\alphafold-db\state`, and `C:\srv\alphafold-db\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "alphafold-db": {
      "command": "alphafold-db-pp-mcp",
      "env": {
        "ALPHAFOLD_DB_HOME": "/srv/alphafold-db"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `ALPHAFOLD_DB_DATA_DIR` overrides an explicit `--home` for that kind. Use `ALPHAFOLD_DB_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `ALPHAFOLD_DB_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `alphafold-db-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

API reads are not stored locally; every command reads the AlphaFold DB API live. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory, and `teach` rows go to `data.db` in the data directory. `alphafold-db-pp-cli doctor` prints the resolved paths and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `alphafold-db-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `ALPHAFOLD_DB_NO_LOCAL_DATA=1`. The response cache is off (`--no-cache`) and nothing new is written locally. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `ALPHAFOLD_DB_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### annotations

Manage annotations

- **`alphafold-db-pp-cli annotations <qualifier>`** - Get all annotations for a UniProt residue range

### complex

Manage complex

- **`alphafold-db-pp-cli complex <qualifier>`** - Get all complex models for a UniProt accession or a model ID. Complex models exist only for some proteins (for example P69905); a 404 means no complex model.

### prediction

Manage prediction

- **`alphafold-db-pp-cli prediction <qualifier>`** - Get all AlphaFold models for a UniProt accession or a model ID.

### sequence

Manage sequence

- **`alphafold-db-pp-cli sequence`** - Retrieve a summary of AlphaFold-predicted structure models available for a
sequence.

### uniprot

Manage uniprot

- **`alphafold-db-pp-cli uniprot <qualifier>`** - Get all AlphaFold models for the UniProt residue range.
- **`alphafold-db-pp-cli confidence <accession>`** - Mean pLDDT and confidence-band fractions for every model of an accession
- **`alphafold-db-pp-cli files <accession> [--kind cif,pae,...] [--all-models]`** - List versioned file URLs (mmCIF, PDB, BinaryCIF, PAE, pLDDT, MSA, AlphaMissense)
- **`alphafold-db-pp-cli download <accession> [--kind cif] [--out DIR] [--all-models]`** - Download model files keeping their versioned names
- **`alphafold-db-pp-cli batch <accession...> | --file FILE`** - One summary row per accession; accessions without a model are listed under `missing`


### hotspots


- **`alphafold-db-pp-cli hotspots`** - Rank residue positions by mean AlphaMissense pathogenicity, keeping only well-modelled residues. Human proteins only (AlphaMissense covers the human proteome; use the human UniProt accession).


### missense


- **`alphafold-db-pp-cli missense`** - Get the AlphaMissense pathogenicity score and class for a substitution, or all substitutions at a position, next to that residue's pLDDT. Human proteins only (AlphaMissense covers the human proteome; use the human UniProt accession).


### pae


- **`alphafold-db-pp-cli pae`** - Get mean, median and max predicted aligned error between two residue ranges to judge whether two domains are placed reliably.


### regions


- **`alphafold-db-pp-cli regions`** - Turn per-residue pLDDT into contiguous low- and high-confidence segments, with ready PyMOL or ChimeraX selections.


### version-check


- **`alphafold-db-pp-cli version-check`** - See which accessions in a set have a newer model version than the one you pinned, and get the version-correct file names.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`alphafold-db-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`alphafold-db-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`alphafold-db-pp-cli learnings list`** - Inspect taught rows
- **`alphafold-db-pp-cli learnings forget <query>`** - Undo a teach
- **`alphafold-db-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`alphafold-db-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`alphafold-db-pp-cli teach-pattern`** - Install a query/resource template up front
- **`alphafold-db-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `ALPHAFOLD_DB_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `alphafold-db-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
alphafold-db-pp-cli annotations Q5VSL9 --type MUTAGEN

# JSON for scripting and agents
alphafold-db-pp-cli annotations Q5VSL9 --type MUTAGEN --json
# Filter to specific fields
alphafold-db-pp-cli annotations Q5VSL9 --type MUTAGEN --json --select accession,annotation,id

# Dry run — show the request without sending
alphafold-db-pp-cli annotations Q5VSL9 --type MUTAGEN --dry-run

# Agent mode — JSON + compact + no prompts in one flag
alphafold-db-pp-cli annotations Q5VSL9 --type MUTAGEN --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Live reads** - every command queries the AlphaFold DB API; GET responses are cached for five minutes (`--no-cache` to bypass)
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
alphafold-db-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `alphafold-db-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/alphafold-db-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\alphafold-db-pp-cli\config.toml` on Windows; `--home`, `ALPHAFOLD_DB_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `ALPHAFOLD_DB_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `ALPHAFOLD_DB_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Check the accession on uniprot.org; `batch` or `version-check` lists accessions with no model under `missing`

### API-specific
- **HTTP 403 Forbidden from alphafold.ebi.ac.uk** — The host rejects some User-Agents; the CLI sends its own. If you call the API directly, pass a descriptive User-Agent such as alphafold-db-pp-cli/0.1.
- **exit code 3 / not found for an accession** — Not every UniProt accession has a model; run alphafold-db-pp-cli batch <accessions> to see which are missing.
- **More records than expected for one accession** — Isoform models (AF-<acc>-2-F1 ...) are returned too; filter with --select or use the canonical F1 model.
- **missense or hotspots says the model has no AlphaMissense annotations** — AlphaMissense covers human proteins; use the human accession (for example P00519 for ABL1, not mouse P00520).
- **complex returns not found** — Complex models exist only for some proteins (for example P69905); use prediction for single-chain models.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**Biopython (Bio.PDB.alphafold_db)**](https://github.com/biopython/biopython) — Python
- [**AlphaFold-MCP-Server**](https://github.com/Augmented-Nature/AlphaFold-MCP-Server) — TypeScript
- [**alphafold-sovereign-mcp**](https://github.com/smaniches/alphafold-sovereign-mcp) — Python
- [**science-skills (alphafold-database-fetch-and-analyze)**](https://github.com/google-deepmind/science-skills) — Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
