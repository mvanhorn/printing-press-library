---
name: pp-facebook
description: "Review group rules, posts and visible discussions. Trigger phrases: `Find groups matching a topic and return their names and group links`, `Read the group description and visible rules`, `Read recent group posts with available links`, `Search recent posts by topic and preserve cards without a direct link`, `Read a post and its visible comments, including replies Facebook has expanded`."
author: "fellowship-dev"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - facebook-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/social-and-messaging/facebook/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# Facebook — Printing Press CLI

## Private source build

This is an unpublished source build. In this directory run
`go build -o facebook-pp-cli ./cmd/facebook-pp-cli` with Go 1.26.12 or newer.
The binary embeds its page reader and requires Node.js 24.2 or newer at runtime.
Use a dedicated Chrome profile signed in to facebook in English with its debugging
endpoint on 127.0.0.1:9223. Keep the endpoint private. No account credentials
are copied into the CLI. Commands only inspect visible content. Results can be
incomplete when the page filters replies or hides links. Stop on verification.

The spec describes local reader operations. Its paths are not public HTTP APIs.
Use `--json` for scripts. Do not put private results in issue reports.

The following installer instructions apply only after publication. Node is required even with the Go install.

## Prerequisites: Install the CLI

This skill drives the `facebook-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install facebook --cli-only
   ```
2. Verify: `facebook-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.12 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/social-and-messaging/facebook/cmd/facebook-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Separate linked posts from cards without a permalink and deduplicate links for follow-up

## When to Use This CLI

Review group rules, posts and visible discussions.

## Anti-triggers

Do not use this CLI for:
- Sending, posting, joining or spending.

## Unique Capabilities

### Review results
- **`digest`** — Separate linked posts from cards without a permalink and deduplicate links for follow-up

  _Keep unknowns explicit when deciding which results to inspect._

  ```bash
  facebook-pp-cli digest --json
  ```
- **`questions`** — Separate visible questions from other comments and preserve reply labels

  ```bash
  facebook-pp-cli questions --post wpbeginnershelp/29796644726619126 --json
  ```
- **`restrictions`** — Highlight promotion and contact restrictions alongside the full visible rules

  ```bash
  facebook-pp-cli restrictions --group wpnontech --json
  ```
- **`requests`** — Find requests for help and label the matching words

  ```bash
  facebook-pp-cli requests --query wordpress --json
  ```
- **`audience`** — Compare public and private group discovery results and unknown visibility

  ```bash
  facebook-pp-cli audience --query wordpress --json
  ```
- **`recurring`** — Count recurring support topics across distinct linked posts

  ```bash
  facebook-pp-cli recurring --group wpbeginnershelp --json
  ```

## Command Reference

**groups** — Read Facebook groups

- `facebook-pp-cli groups feed` — Read recent group posts with available links
- `facebook-pp-cli groups find` — Find groups matching a topic and return their names and group links
- `facebook-pp-cli groups get` — Read the group description and visible rules

**posts** — Read Facebook posts

- `facebook-pp-cli posts find` — Search recent posts by topic and preserve cards without a direct link
- `facebook-pp-cli posts thread` — Read a post and its visible comments, including replies Facebook has expanded

**watchlist** — WordPress discovery index of names and links only

- `facebook-pp-cli watchlist` — List WordPress search titles and links for local indexing

**audience**

- `facebook-pp-cli audience` — Compare public and private group discovery results and unknown visibility

**digest**

- `facebook-pp-cli digest` — Separate linked posts from cards without a permalink and deduplicate links for follow-up

**questions**

- `facebook-pp-cli questions` — Separate visible questions from other comments and preserve reply labels

**recurring**

- `facebook-pp-cli recurring` — Count recurring support topics across distinct linked posts

**requests**

- `facebook-pp-cli requests` — Find requests for help and label the matching words

**restrictions**

- `facebook-pp-cli restrictions` — Highlight promotion and contact restrictions alongside the full visible rules

## Freshness

Only `facebook-pp-cli watchlist` has an automatic index refresh. Use
`--data-source live` to read without refreshing the index, or set
`FACEBOOK_NO_AUTO_REFRESH=1` to skip automatic refresh.
Use `sync` for a deliberate refresh. `search wordpress --data-source local`
reads previously indexed titles. It can include old results.

### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
facebook-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching runnable command. Curated features and promoted commands keep their descriptions as ranking boosts, and an exact command path or name outranks a fuzzy match. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Recipes

### Digest

```bash
facebook-pp-cli digest --json
```

Separate linked posts from cards without a permalink and deduplicate links for follow-up

### Questions

```bash
facebook-pp-cli questions --post wpbeginnershelp/29796644726619126 --json
```

Separate visible questions from other comments and preserve reply labels

### Restrictions

```bash
facebook-pp-cli restrictions --group wpnontech --json
```

Highlight promotion and contact restrictions alongside the full visible rules

### Requests

```bash
facebook-pp-cli requests --query wordpress --json
```

Find requests for help and label the matching words

### Audience

```bash
facebook-pp-cli audience --query wordpress --json
```

Compare public and private group discovery results and unknown visibility

### Recurring

```bash
facebook-pp-cli recurring --group wpbeginnershelp --json
```

Count recurring support topics across distinct linked posts

## Auth Setup

Requires Node.js 24.2+ and a dedicated Chrome signed in to Facebook in English on loopback port 9223. No API token. Stop at verification prompts.

Run `facebook-pp-cli doctor` to inspect paths. Use a live read to verify sign-in.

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
  facebook-pp-cli watchlist --agent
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

- Use `--home <dir>` for one invocation, or set `FACEBOOK_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `FACEBOOK_CONFIG_DIR`, `FACEBOOK_DATA_DIR`, `FACEBOOK_STATE_DIR`, `FACEBOOK_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `FACEBOOK_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains durable local data such as `data.db`. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Run `facebook-pp-cli doctor --fail-on warn` to surface path warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

  ```json
  {
    "mcpServers": {
      "facebook": {
        "command": "facebook-pp-mcp",
        "env": {
          "FACEBOOK_HOME": "/srv/facebook"
        }
      }
    }
  }
  ```

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `FACEBOOK_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `FACEBOOK_HOME`, or `doctor` will not find files left under the former root.

The unencrypted local index stores WordPress discovery titles and links. Keep it private. Use live reads to confirm current details.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
facebook-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
facebook-pp-cli feedback --stdin < notes.txt
facebook-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `FACEBOOK_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `FACEBOOK_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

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
facebook-pp-cli profile save briefing --json
facebook-pp-cli --profile briefing watchlist
facebook-pp-cli profile list --json
facebook-pp-cli profile show briefing
facebook-pp-cli profile delete briefing --yes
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

1. **Empty, `help`, or `--help`** → show `facebook-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go build -o facebook-pp-mcp ./cmd/facebook-pp-mcp
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add facebook-pp-mcp -- facebook-pp-mcp
   ```
3. Verify: `claude mcp list`

## Direct Use

1. Check if installed: `which facebook-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   facebook-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `facebook-pp-cli <command> --help`.

## More comments

Use `facebook-pp-cli posts thread --post GROUP/POST_ID --expand --timeout 3m`
to open up to 20 visible English comment and reply controls. Expansion is CLI-only. Check
`expansion.stopped` and `expansion.controlsLeft` before interpreting the count.
Facebook can hide comments, truncate text or load more on scroll.
