---
name: pp-meetup
description: "Search, sync, and track public Meetup.com events and groups from one Go binary — no Meetup Pro API key required, plus local SQLite drift tracking and iCalendar export. Trigger phrases: `meetup events in <city>`, `find meetup events`, `sync meetup events`, `watch meetup events`, `use meetup`, `run meetup-pp-cli`."
author: "praburajasekaran"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - meetup-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/social-and-messaging/meetup/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# Meetup — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `meetup-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install meetup --cli-only
   ```
2. Verify: `meetup-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/social-and-messaging/meetup/cmd/meetup-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

## When to Use This CLI

Use `meetup-pp-cli` whenever you need live public Meetup.com event or group discovery without a Meetup Pro API key, deduplicated multi-query city agendas with fake-online filtering, local SQLite drift tracking (`sync` / `watch`), offline search (`local`), or `.ics` calendar export (`ics`).

## Core Commands

### Search upcoming events
```bash
meetup-pp-cli events search --query founders --city Chennai --in-person --strict --days 21 --json
```

### Get full event details (description, venue, eligibility, fee)
```bash
meetup-pp-cli events get 317929582 --json
```

### Search groups & list group events
```bash
meetup-pp-cli groups search --query startup --city Chennai --json
meetup-pp-cli groups get makers-tribe --json
meetup-pp-cli groups events makers-tribe --in-person --json
```

### Multi-query deduplicated agenda (recommended for digests & automations)
```bash
meetup-pp-cli agenda --city Chennai --queries founders,business,marketing,freelancers --in-person --strict --category "Career & Business,Technology" --days 21 --exclude "python,kubernetes,dev carnival" --save --json
```

### Sync, watch drift, offline search, and ICS export
```bash
meetup-pp-cli sync --city Chennai --queries founders,business,marketing --in-person --days 21 --json
meetup-pp-cli watch --json
meetup-pp-cli local --query founders --in-person --json
meetup-pp-cli ics --local --in-person --out meetups.ics
```
