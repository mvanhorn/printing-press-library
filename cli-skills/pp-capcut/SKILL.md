---
name: pp-capcut
description: "Printing Press CLI for CapCut. Search CapCut templates and prepare production inputs from the terminal"
author: "bobe"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - capcut-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/media-and-entertainment/capcut/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# CapCut — Printing Press CLI

## Local build

Build from the local checkout with Go 1.26.11 or newer.

```bash
go build -o capcut-pp-cli ./cmd/capcut-pp-cli
./capcut-pp-cli --version
```

Put the binary on PATH for the commands below. The following prerequisites apply to a published catalog release.

## Prerequisites: Install the CLI

This skill drives the `capcut-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install capcut --cli-only
   ```
2. Verify: `capcut-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/capcut/cmd/capcut-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Explora plantillas y el catálogo del MCP oficial. Guarda referencias, revisa borradores y compara cotizaciones de CapCut como datos que puedes usar en tus scripts.

## When Not to Use This CLI

Use the CapCut editor for uploads, timeline editing, generation, subtitles, export, and publishing. This CLI queries catalogs, reads permitted draft snapshots, and processes supplied production files.

`--ca-cert`, `CAPCUT_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `CAPCUT_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. `doctor` reports the trust in use and names the setting that fixes a chain or hostname failure.

## Unique Capabilities

### Referencias
- **`shortlist compose`** — Reúne plantillas y materiales en una selección deduplicada.

  _Prepara referencias de una misma pieza para el equipo._

  ```bash
  capcut-pp-cli shortlist compose --templates templates.json --materials materials.json
  ```

### Producción
- **`footage manifest`** — Valida nombres, extensiones y tamaños de los archivos en orden.

  _Revisa los archivos fuente antes de subirlos._

  ```bash
  capcut-pp-cli footage manifest intro.mp4 detalle.mp4 cierre.mp4
  ```
- **`drafts review`** — Comprueba la posición y duración de los segmentos de audio y video seleccionados en dos archivos STDraft.

  _Comprueba las partes que deben preservarse durante una revisión._

  ```bash
  capcut-pp-cli drafts review --before original.json --after revision.json --segment intro
  ```
- **`workflow preflight`** — Valida argumentos con una copia local del catálogo de esquemas de CapCut.

  _Verifica una solicitud antes de enviarla al MCP._

  ```bash
  capcut-pp-cli workflow preflight --tool capcut_template_search --input request.json
  ```

### Costos
- **`credits compare`** — Compara costos observados con un presupuesto.

  _Compara variantes a partir de cotizaciones reales guardadas._

  ```bash
  capcut-pp-cli credits compare --input quotes.json --budget 500
  ```

## Command Reference

**oauth** — Read CapCut's published OAuth metadata

- `capcut-pp-cli oauth resource` — Show the CapCut OAuth resource and scopes
- `capcut-pp-cli oauth server` — Show the CapCut OAuth server metadata


- `capcut-pp-cli tools list --json` discovers the live CapCut tool catalog.
- `capcut-pp-cli templates find 'Vertical product showcase' --count 3 --json` searches templates.
- `capcut-pp-cli workflow preflight --tool capcut_template_search --input request.json --json` validates local arguments against the tool schema.

CapCut controls protected operation availability for standalone clients. Use the returned errors and tool catalog to diagnose account or client eligibility.

### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
capcut-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching command from this CLI's curated feature index. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Auth Setup

Run `capcut-pp-cli auth login` and authorize CapCut in the browser. The CLI registers a public OAuth client and uses PKCE S256 with a local callback. Run `capcut-pp-cli account status --json` to verify protected access. `capcut-pp-cli tools list` is public.

Run `capcut-pp-cli doctor` to verify setup.

## Agent Mode

For query and local workflow commands, `--agent` expands to `--json --compact --no-input --no-color`. Run OAuth login separately because it requires browser consent.

Output flags for supported commands:

- `--json` — one JSON document on stdout
- `--compact` — keep identity/status/timestamp fields; does not change the document vs stream shape
- `--csv` / `--plain` — tabular rows (collection envelopes unwrap to the row array). `--csv` prefixes `'` on a cell or header key that starts with `=`, `+`, `-`, `@`, tab, CR, or LF (fullwidth `＝＋－＠` too) so a spreadsheet does not run it as a formula; a plain signed number such as `-5` or `+2.5e3` is unchanged.
- `--quiet` — one identity value per row, no envelope

- **Pipeable** — JSON on stdout, errors on stderr
- **Filterable** — `--select` keeps a subset of fields. Dotted paths descend into nested structures; arrays traverse element-wise. Critical for keeping context small on verbose APIs:

  ```bash
  capcut-pp-cli oauth resource --agent
  ```
- **Previewable** — custom `--dry-run` reports the planned action and skips input validation, network calls, and local data reads. Use `workflow preflight` without that flag to validate a request file.
- **Local workflows** — inspect and combine the files supplied on the command line
- **Non-interactive queries** — supply operands on the command line
- **Search and inspection** — template searches create a search job and return its ID

### Response envelope

With `--agent`, use `.results` for the payload and `.meta.source` for provenance when those fields are present. With `--json`, use the returned command payload directly.

## Paths and state

Agents should treat the CLI's path resolver as part of the runtime contract:

- Use `--home <dir>` for one invocation, or set `CAPCUT_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `CAPCUT_CONFIG_DIR`, `CAPCUT_DATA_DIR`, `CAPCUT_STATE_DIR`, `CAPCUT_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `CAPCUT_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains `credentials.toml`, `data.db`, cookies, and auth sidecars. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Stored secrets live in `credentials.toml` under the data dir. Existing legacy `config.toml` secrets are read for compatibility and leave `config.toml` on the first auth write.
- Run `capcut-pp-cli doctor --fail-on warn` to surface path and credential-location warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

  ```json
  {
    "mcpServers": {
      "capcut": {
        "command": "capcut-pp-mcp",
        "env": {
          "CAPCUT_HOME": "/srv/capcut"
        }
      }
    }
  }
  ```

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `CAPCUT_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `CAPCUT_HOME`, or `doctor` will not find credentials left under the former root.

Local files and cache rely on OS account permissions and disk encryption. Commands such as `drafts review` read the explicit input files. `local-data purge` previews framework cache removal and requires `--yes` to remove it.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
capcut-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
capcut-pp-cli feedback --stdin < notes.txt
capcut-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `CAPCUT_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `CAPCUT_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

Write what *surprised* you, not a bug report. Short, specific, one line: that is the part that compounds.

## Output Delivery

Every command accepts `--deliver <sink>`. The output goes to the named sink in addition to (or instead of) stdout, so agents can route command results without hand-piping. Three sinks are supported:

| Sink | Effect |
|------|--------|
| `stdout` | Default; write to stdout only |
| `file:<path>` | Atomically write output to `<path>` as a private 0600 file (exclusive randomly named temp in the destination directory, then rename; a planted symlink is not followed). Binary-response commands write decoded payload bytes (not the base64 JSON envelope) and print a small JSON receipt on stdout; `--json`/`--csv` do not refuse when this sink is set. |
| `webhook:<url>` | POST the output body to the URL (`application/json`). Redirects are not followed; a 3xx response fails the delivery and the body is not sent to the `Location`. |

Unknown schemes are refused with a structured error naming the supported set. Webhook failures, including redirects, return non-zero and log the URL and HTTP status on stderr.

## Named Profiles

A profile is a saved set of flag values, reused across invocations. Use it when a scheduled or recurring agent reuses the same saved flags while providing different input each run.

```
capcut-pp-cli profile save briefing --json
capcut-pp-cli --profile briefing oauth resource
capcut-pp-cli profile list --json
capcut-pp-cli profile show briefing
capcut-pp-cli profile delete briefing --yes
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

1. **Empty, `help`, or `--help`** → show `capcut-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go build -o capcut-pp-mcp ./cmd/capcut-pp-mcp
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add capcut-pp-mcp -- capcut-pp-mcp
   ```
3. Verify: `claude mcp list`

## Direct Use

1. Check if installed: `which capcut-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   capcut-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `capcut-pp-cli <command> --help`.
