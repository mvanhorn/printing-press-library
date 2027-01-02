---
name: pp-upwork
description: "Compare new jobs, proposal activity, Connects and invitations. Trigger phrases: `Search recent jobs with buyer and proposal details`, `Inspect one job, its buyer, activity and proposal cost`, `Read pending job invitations for the signed-in freelancer, including an explicit empty inbox`."
author: "fellowship-dev"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - upwork-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/developer-tools/upwork/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# Upwork — Printing Press CLI

## Private source build

This is an unpublished source build. In this directory run
`go build -o upwork-pp-cli ./cmd/upwork-pp-cli` with Go 1.26.12 or newer.
The binary embeds its page reader and requires Node.js 24.2 or newer at runtime.
Use a dedicated Chrome profile signed in to upwork in English with its debugging
endpoint on 127.0.0.1:9223. Keep the endpoint private. No account credentials
are copied into the CLI. Commands only inspect visible content. Results can be
incomplete when the page filters replies or hides links. Stop on verification.

The spec describes local reader operations. Its paths are not public HTTP APIs.
Use `--json` for scripts. Do not put private results in issue reports.

The following installer instructions apply only after publication. Node is required even with the Go install.

## Prerequisites: Install the CLI

This skill drives the `upwork-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install upwork --cli-only
   ```
2. Verify: `upwork-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.12 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/upwork/cmd/upwork-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Rank jobs by the upper end of their proposal range and separate unknown competition

## When to Use This CLI

Compare new jobs, proposal activity, Connects and invitations.

## Anti-triggers

Do not use this CLI for:
- Sending, posting, joining or spending.

## Unique Capabilities

### Review results
- **`shortlist`** — Rank jobs by the upper end of their proposal range and separate unknown competition

  _Keep unknowns explicit when deciding which results to inspect._

  ```bash
  upwork-pp-cli shortlist --json
  ```
- **`verification`** — Separate verified payments, unverified buyers and missing evidence

  ```bash
  upwork-pp-cli verification --query wordpress --json
  ```
- **`contracts`** — Split hourly and fixed price jobs without mixing their budgets

  ```bash
  upwork-pp-cli contracts --query wordpress --json
  ```
- **`competition`** — Compare proposal bands and report the median bounded ceiling

  ```bash
  upwork-pp-cli competition --query wordpress --json
  ```
- **`repairs`** — Identify maintenance work and show the exact signals in each listing

  ```bash
  upwork-pp-cli repairs --query wordpress --json
  ```
- **`connects`** — Calculate the Connects shortfall for a job without applying

  ```bash
  upwork-pp-cli connects --id ~022138013448138754940 --json
  ```

## Command Reference

**invitations** — Read Upwork invitations

- `upwork-pp-cli invitations` — Read pending job invitations for the signed-in freelancer, including an explicit empty inbox

**listings** — Read Upwork listings

- `upwork-pp-cli listings detail` — Inspect one job, its buyer, activity and proposal cost
- `upwork-pp-cli listings find` — Search recent jobs with buyer and proposal details

**watchlist** — WordPress discovery index of names and links only

- `upwork-pp-cli watchlist` — List WordPress search titles and links for local indexing

**competition**

- `upwork-pp-cli competition` — Compare proposal bands and report the median bounded ceiling

**connects**

- `upwork-pp-cli connects` — Calculate the Connects shortfall for a job without applying

**contracts**

- `upwork-pp-cli contracts` — Split hourly and fixed price jobs without mixing their budgets

**repairs**

- `upwork-pp-cli repairs` — Identify maintenance work and show the exact signals in each listing

**shortlist**

- `upwork-pp-cli shortlist` — Rank jobs by the upper end of their proposal range and separate unknown competition

**verification**

- `upwork-pp-cli verification` — Separate verified payments, unverified buyers and missing evidence

## Freshness

Only `upwork-pp-cli watchlist` has an automatic index refresh. Use
`--data-source live` to read without refreshing the index, or set
`UPWORK_NO_AUTO_REFRESH=1` to skip automatic refresh.
Use `sync` for a deliberate refresh. `search wordpress --data-source local`
reads previously indexed titles. It can include old results.

### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
upwork-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching runnable command. Curated features and promoted commands keep their descriptions as ranking boosts, and an exact command path or name outranks a fuzzy match. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Recipes

### Shortlist

```bash
upwork-pp-cli shortlist --json
```

Rank jobs by the upper end of their proposal range and separate unknown competition

### Verification

```bash
upwork-pp-cli verification --query wordpress --json
```

Separate verified payments, unverified buyers and missing evidence

### Contracts

```bash
upwork-pp-cli contracts --query wordpress --json
```

Split hourly and fixed price jobs without mixing their budgets

### Competition

```bash
upwork-pp-cli competition --query wordpress --json
```

Compare proposal bands and report the median bounded ceiling

### Repairs

```bash
upwork-pp-cli repairs --query wordpress --json
```

Identify maintenance work and show the exact signals in each listing

### Connects

```bash
upwork-pp-cli connects --id ~022138013448138754940 --json
```

Calculate the Connects shortfall for a job without applying

## Auth Setup

Requires Node.js 24.2+ and a dedicated Chrome signed in to Upwork in English on loopback port 9223. No API token. Stop at verification prompts.

Run `upwork-pp-cli doctor` to inspect paths. Use a live read to verify sign-in.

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
  upwork-pp-cli watchlist --agent
  ```
- **Previewable** — `--dry-run` shows the request without sending. A completed dry run exits 0 with `"success": true` and `"dry_run": true` and no HTTP `status`; validation failures still exit non-zero with `"success": false`.
- **Non-interactive** — never prompts, every input is a flag
- **Read-only** — do not use this CLI for create, update, delete, publish, comment, upvote, invite, order, send, or other mutating requests

### Response envelope

Commands that read from the local store or the API wrap output in a provenance envelope:

```json
{
  "meta": {"source": "live" | "local", "synced_at": "...", "reason": "..."},
  "results": <data>
}
```

Parse `.results` for data and `.meta.source` to know whether it's live or local. A human-readable `N results (live)` summary is printed to stderr only when stdout is a terminal AND no machine-format flag (`--json`, `--csv`, `--compact`, `--quiet`, `--plain`, `--select`) is set — piped/agent consumers and explicit-format runs get pure JSON on stdout.

On a single list page, `meta.count` is the response `count` when that field is a non-negative integer, and the collection total otherwise. When the response has both a page-size `count` and a separate total, `meta.count` stays the page size and `meta.total_count` is that total. `meta.total_count` stays unset when the response has only one of them.

## Paths and state

Agents should treat the CLI's path resolver as part of the runtime contract:

- Use `--home <dir>` for one invocation, or set `UPWORK_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `UPWORK_CONFIG_DIR`, `UPWORK_DATA_DIR`, `UPWORK_STATE_DIR`, `UPWORK_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `UPWORK_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains durable local data such as `data.db`. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Run `upwork-pp-cli doctor --fail-on warn` to surface path warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

  ```json
  {
    "mcpServers": {
      "upwork": {
        "command": "upwork-pp-mcp",
        "env": {
          "UPWORK_HOME": "/srv/upwork"
        }
      }
    }
  }
  ```

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `UPWORK_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `UPWORK_HOME`, or `doctor` will not find files left under the former root.

The unencrypted local index stores WordPress discovery titles and links. Keep it private. Use live reads to confirm current details.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
upwork-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
upwork-pp-cli feedback --stdin < notes.txt
upwork-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `UPWORK_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `UPWORK_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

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
upwork-pp-cli profile save briefing --json
upwork-pp-cli --profile briefing watchlist
upwork-pp-cli profile list --json
upwork-pp-cli profile show briefing
upwork-pp-cli profile delete briefing --yes
```

Explicit flags always win over profile values; profile values win over defaults. `agent-context` lists all available profiles under `available_profiles` so introspecting agents discover them at runtime.

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 2 | Usage error (wrong arguments) |
| 3 | Resource not found |
| 5 | API error (upstream issue) |
| 7 | Rate limited or blocked by a firewall or bot challenge (back off; do not retry immediately) |
| 10 | Config error |

## Argument Parsing

Parse `$ARGUMENTS`:

1. **Empty, `help`, or `--help`** → show `upwork-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go build -o upwork-pp-mcp ./cmd/upwork-pp-mcp
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add upwork-pp-mcp -- upwork-pp-mcp
   ```
3. Verify: `claude mcp list`

## Direct Use

1. Check if installed: `which upwork-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   upwork-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `upwork-pp-cli <command> --help`.
