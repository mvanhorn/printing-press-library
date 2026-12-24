# RxNorm CLI

**Turn any drug name, misspelling, or NDC into RxNorm identifiers, with profiles, NDC audits, remaps, and drug classes in one keyless CLI.**

Every RxNav RxNorm and RxClass REST resource as a typed command, plus a resolve cascade that picks the best RXCUI, a one-shot drug card, batch NDC audits, and release remaps. Calls stay under the NLM 20 requests per second limit automatically.

## Install

The recommended path installs both the `rxnorm-pp-cli` binary and the `pp-rxnorm` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install rxnorm
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install rxnorm --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install rxnorm --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install rxnorm --agent claude-code
npx -y @mvanhorn/printing-press-library install rxnorm --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/health/rxnorm/cmd/rxnorm-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/rxnorm-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install rxnorm --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-rxnorm --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-rxnorm --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install rxnorm --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/rxnorm-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/health/rxnorm/cmd/rxnorm-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "rxnorm": {
      "command": "rxnorm-pp-mcp"
    }
  }
}
```

</details>

## Authentication

No API key or account. RxNav is a free NLM service; the only rule is the 20 requests per second per IP limit. The batch and fan-out commands (resolve, card, ndc audit, remap, class-overlap, valueset, crosswalk) cap themselves at 20 requests per second; for scripted loops over the endpoint commands, pass --rate-limit 20.

## Quick Start

```bash
# Check the install without touching the network
rxnorm-pp-cli doctor --dry-run

# Normalize a free-text drug name to an RXCUI
rxnorm-pp-cli resolve "lipitor 20 mg"

# See properties, brands, generic, NDCs, and classes together
rxnorm-pp-cli card atorvastatin

# Check an NDC's status and RxNorm mapping
rxnorm-pp-cli ndc audit 0071-0155-23

```

## Unique Features

### Normalization
- **`resolve`** — Turn any drug string, misspelling, or NDC into the best RXCUI with match method and confidence.

  _Reach for this whenever free text must become a canonical RxNorm identifier._

  ```bash
  rxnorm-pp-cli resolve "lipitor 20 mg" --agent
  ```
- **`ndc audit`** — Normalize a list of NDCs in any format and report status, RXCUI, and labeler for each.

  _Use it to clean claim or inventory NDC lists before analysis._

  ```bash
  rxnorm-pp-cli ndc audit 0071-0155-23 00069306030 --agent
  ```
- **`remap`** — Find retired or remapped RXCUIs in a list and their current active replacements.

  _Run it after each monthly RxNorm release to keep stored identifiers current._

  ```bash
  rxnorm-pp-cli remap 1000004 617314 --agent
  ```
- **`crosswalk`** — Map RXCUIs to their source codes such as VUID, MMSL, SNOMED CT, and ATC in one table.

  _Use it when an interface needs RxNorm IDs translated to another vocabulary._

  ```bash
  rxnorm-pp-cli crosswalk 83367 617312 --agent
  ```

### Drug profiles
- **`card`** — One record with a drug's properties, ingredients, brands, generic, NDC count, and drug classes.

  _Use it when an agent needs the whole picture of one drug without chaining calls._

  ```bash
  rxnorm-pp-cli card atorvastatin --agent
  ```
- **`class-overlap`** — Show drug classes shared by two or more drugs in a medication list.

  _Use it as a mechanical therapeutic-duplication flag during med list review._

  ```bash
  rxnorm-pp-cli class-overlap lisinopril benazepril metoprolol --agent
  ```
- **`valueset`** — Expand a drug class into its clinical and branded products, optionally with NDCs.

  _Use it to build class-based value sets for quality measures or formularies._

  ```bash
  rxnorm-pp-cli valueset N02BA --rela-source ATC --agent
  ```

## Recipes

### Normalize a list of meds

```bash
rxnorm-pp-cli resolve --file meds.txt --agent
```

Each line becomes an RXCUI with method and confidence.

### Narrow a drug card for an agent

```bash
rxnorm-pp-cli card atorvastatin --agent --select rxcui,name,generic,classes
```

Keep only the fields the agent needs from the joined profile.

### Audit claim NDCs

```bash
rxnorm-pp-cli ndc audit 0071-0155-23 00069306030 --agent
```

Status, RXCUI, and labeler for each NDC regardless of format.

### Check for duplicate therapy

```bash
rxnorm-pp-cli class-overlap lisinopril benazepril --agent
```

Lists classes both drugs share.

## Usage

Run `rxnorm-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `RXNORM_CONFIG_DIR`, `RXNORM_DATA_DIR`, `RXNORM_STATE_DIR`, or `RXNORM_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `RXNORM_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export RXNORM_HOME=/srv/rxnorm
rxnorm-pp-cli doctor
```

Under `RXNORM_HOME=/srv/rxnorm`, the four dirs resolve to `/srv/rxnorm/config`, `/srv/rxnorm/data`, `/srv/rxnorm/state`, and `/srv/rxnorm/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:RXNORM_HOME = "C:\srv\rxnorm"
rxnorm-pp-cli doctor
```

Under `$env:RXNORM_HOME = "C:\srv\rxnorm"`, the four dirs resolve to `C:\srv\rxnorm\config`, `C:\srv\rxnorm\data`, `C:\srv\rxnorm\state`, and `C:\srv\rxnorm\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "rxnorm": {
      "command": "rxnorm-pp-mcp",
      "env": {
        "RXNORM_HOME": "/srv/rxnorm"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `RXNORM_DATA_DIR` overrides an explicit `--home` for that kind. Use `RXNORM_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `RXNORM_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `rxnorm-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `rxnorm-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `rxnorm-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `RXNORM_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `RXNORM_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### approximate-term

Fuzzy-match a drug string to concepts

- **`rxnorm-pp-cli approximate-term`** - Get concepts and atoms approximately matching a query with scores (getApproximateMatch)

### brands

Brands containing specified ingredients

- **`rxnorm-pp-cli brands`** - Get brands containing all specified ingredient RXCUIs (getMultiIngredBrand)

### concepts

List concepts by term type, status or reformulation

- **`rxnorm-pp-cli concepts by-status`** - List concepts with the given status (getAllConceptsByStatus)
- **`rxnorm-pp-cli concepts by-tty`** - List concepts with the given term types (getAllConceptsByTTY)
- **`rxnorm-pp-cli concepts reformulation`** - List concepts related by reformulation_of (getReformulationConcepts)

### display-names

Auto-complete vocabulary

- **`rxnorm-pp-cli display-names`** - Get all strings used for drug name auto-completion (getDisplayTerms). Large response.

### drugs

Find drug products related to a name

- **`rxnorm-pp-cli drugs`** - Get drug products (SCD, SBD, packs) related to an ingredient, brand or drug name (getDrugs)

### meta

RxNorm metadata: versions, identifier types, term types, relationships, properties

- **`rxnorm-pp-cli meta id-types`** - Identifier types accepted by rxcui find-by-id (getIdTypes)
- **`rxnorm-pp-cli meta prop-categories`** - Property categories (getPropCategories)
- **`rxnorm-pp-cli meta prop-names`** - Property names (getPropNames)
- **`rxnorm-pp-cli meta rela-paths`** - Relationship paths from one term type to another (getRelaPaths)
- **`rxnorm-pp-cli meta rela-types`** - RxNorm relationship types (getRelaTypes)
- **`rxnorm-pp-cli meta source-types`** - Source vocabularies (getSourceTypes)
- **`rxnorm-pp-cli meta term-types`** - RxNorm term types (getTermTypes)
- **`rxnorm-pp-cli meta version`** - RxNorm data set and API versions (getRxNormVersion)

### ndc

Look up National Drug Codes: status, properties and related NDCs

- **`rxnorm-pp-cli ndc by-status`** - List NDCs with a given status (getAllNDCsByStatus). Large response.
- **`rxnorm-pp-cli ndc properties`** - Get NDC details: labeler, packaging, marketing category (getNDCProperties)
- **`rxnorm-pp-cli ndc related`** - Get NDCs related by product, concept or drug (findRelatedNDCs)
- **`rxnorm-pp-cli ndc status`** - Get the status and RxNorm mapping history of an NDC (getNDCStatus)

### rxclass

RxClass drug classes: classes for a drug, class members, hierarchy and similarity

- **`rxnorm-pp-cli rxclass all`** - List all classes, optionally limited by class type (getAllClasses)
- **`rxnorm-pp-cli rxclass by-drug-name`** - Get classes containing a drug by name (getClassByRxNormDrugName)
- **`rxnorm-pp-cli rxclass by-id`** - Find classes by class identifier (findClassesById)
- **`rxnorm-pp-cli rxclass by-name`** - Find classes by class name (findClassByName)
- **`rxnorm-pp-cli rxclass by-rxcui`** - Get classes containing a drug RXCUI (getClassByRxNormDrugId)
- **`rxnorm-pp-cli rxclass context`** - Get paths from a class to the root of its hierarchies (getClassContexts)
- **`rxnorm-pp-cli rxclass graph`** - Get classes along the path from a class to the root (getClassGraphBySource)
- **`rxnorm-pp-cli rxclass members`** - Get drug members of a class (getClassMembers)
- **`rxnorm-pp-cli rxclass rela-sources`** - List sources of drug-class relations (getSourcesOfDrugClassRelations)
- **`rxnorm-pp-cli rxclass relas`** - List relationships expressed by a relation source (getRelas)
- **`rxnorm-pp-cli rxclass similar`** - Classes with similar clinically-significant ingredients (findSimilarClassesByClass)
- **`rxnorm-pp-cli rxclass spelling-suggestions`** - Drug or class names similar to a string (getSpellingSuggestions)
- **`rxnorm-pp-cli rxclass tree`** - Get subclasses or descendants of a class (getClassTree)
- **`rxnorm-pp-cli rxclass types`** - List class types (getClassTypes)

### rxcui

Look up RxNorm concepts by name or identifier and explore a concept's properties, relations, NDCs and history

- **`rxnorm-pp-cli rxcui active`** - Find active products approximately corresponding to an archived or obsolete product (findActiveProducts)
- **`rxnorm-pp-cli rxcui all-properties`** - Get concept details by property category (getAllProperties)
- **`rxnorm-pp-cli rxcui all-related`** - Get all concepts related directly or indirectly to a concept (getAllRelatedInfo)
- **`rxnorm-pp-cli rxcui filter`** - Return the RXCUI only if it has the given property value (filterByProperty)
- **`rxnorm-pp-cli rxcui find-by-id`** - Find RXCUIs associated with an identifier from another vocabulary, e.g. NDC or ATC (findRxcuiById)
- **`rxnorm-pp-cli rxcui find-by-string`** - Find RXCUIs whose name matches a drug string (findRxcuiByString)
- **`rxnorm-pp-cli rxcui generic`** - Get the unbranded concept corresponding to a branded product (getGenericProduct)
- **`rxnorm-pp-cli rxcui historical-ndcs`** - Get every NDC ever associated with a concept (getAllHistoricalNDCs)
- **`rxnorm-pp-cli rxcui history-status`** - Get status, history, remapping and attributes of a concept (getRxcuiHistoryStatus)
- **`rxnorm-pp-cli rxcui name`** - Get the name of a concept (getRxNormName)
- **`rxnorm-pp-cli rxcui ndcs`** - Get National Drug Codes currently associated with a concept (getNDCs)
- **`rxnorm-pp-cli rxcui properties`** - Get concept name, term type and synonym (getRxConceptProperties)
- **`rxnorm-pp-cli rxcui property`** - Get one property of a concept (getRxProperty)
- **`rxnorm-pp-cli rxcui proprietary`** - Get strings from RxNorm source vocabularies for a concept (getProprietaryInformation)
- **`rxnorm-pp-cli rxcui related`** - Get concepts related by term type (tty) or relationship (rela) (getRelatedByType / getRelatedByRelationship)

### spelling-suggestions

Spelling suggestions for drug names

- **`rxnorm-pp-cli spelling-suggestions`** - Get drug name strings similar to a misspelled name (getSpellingSuggestions)


### card


- **`rxnorm-pp-cli card`** - One record with a drug's properties, ingredients, brands, generic, NDC count, and drug classes.


### class-overlap


- **`rxnorm-pp-cli class-overlap`** - Show drug classes shared by two or more drugs in a medication list.


### crosswalk


- **`rxnorm-pp-cli crosswalk`** - Map RXCUIs to their source codes such as VUID, MMSL, SNOMED CT, and ATC in one table.


### ndc


- **`rxnorm-pp-cli ndc audit`** - Normalize a list of NDCs in any format and report status, RXCUI, and labeler for each.


### remap


- **`rxnorm-pp-cli remap`** - Find retired or remapped RXCUIs in a list and their current active replacements.


### resolve


- **`rxnorm-pp-cli resolve`** - Turn any drug string, misspelling, or NDC into the best RXCUI with match method and confidence.


### valueset


- **`rxnorm-pp-cli valueset`** - Expand a drug class into its clinical and branded products, optionally with NDCs.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`rxnorm-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`rxnorm-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`rxnorm-pp-cli learnings list`** - Inspect taught rows
- **`rxnorm-pp-cli learnings forget <query>`** - Undo a teach
- **`rxnorm-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`rxnorm-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`rxnorm-pp-cli teach-pattern`** - Install a query/resource template up front
- **`rxnorm-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `RXNORM_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `rxnorm-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
rxnorm-pp-cli approximate-term --term lipitr

# JSON for scripting and agents
rxnorm-pp-cli approximate-term --term lipitr --json
# Filter to specific fields by name
rxnorm-pp-cli approximate-term --term lipitr --json --select <field>[,<field>...]

# Dry run — show the request without sending
rxnorm-pp-cli approximate-term --term lipitr --dry-run

# Agent mode — JSON + compact + no prompts in one flag
rxnorm-pp-cli approximate-term --term lipitr --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
rxnorm-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `rxnorm-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/rxnorm-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\rxnorm-pp-cli\config.toml` on Windows; `--home`, `RXNORM_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `RXNORM_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `RXNORM_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Check the RXCUI or NDC with `rxnorm-pp-cli resolve <name>` or `rxnorm-pp-cli ndc audit <ndc>`

### API-specific
- **HTTP 429 or empty responses during big batches** — Lower the request rate with --rate-limit 10 and retry; NLM caps clients at 20 requests per second
- **resolve returns no match** — Try a shorter string such as the ingredient name, or run rxnorm-pp-cli spelling-suggestions --name ambienn

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**medical-terminologies-mcp**](https://github.com/sidneybissoli/medical-terminologies-mcp) — TypeScript
- [**medical-mcp**](https://github.com/JamesANZ/medical-mcp) — TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
