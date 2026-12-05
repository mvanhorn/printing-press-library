# Homebrew CLI Absorb Manifest

Gate decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Accepted the recommended shipping scope: read-only commands only; nothing needs paid plans, credentials or keys, so nothing was dropped. No stubs.

Sources surveyed: brew CLI (`brew info --json`, `brew search`, `brew deps --tree`, `brew uses`, `brew info --analytics`), formulae.brew.sh web pages, nagypeterjob/brew-mcp (Go MCP server wrapping local brew), ihiteshgupta/homebrew-mcp (Python MCP managing local brew), timmKal01/homebrew-package-lookup (Apify actor over formulae.brew.sh).

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Formula info (brew info --json) | brew CLI, brew-mcp | (generated endpoint) formula get | No brew install needed, --agent JSON, --select |
| 2 | Cask info | brew CLI, homebrew-package-lookup | (generated endpoint) cask get | Works on Linux/CI without brew |
| 3 | List all formulae / casks | formulae.brew.sh | (generated endpoint) formula list-formulae | Synced into SQLite |
| 4 | Search packages by name/desc | brew search, brew-mcp search | homebrew-pp-cli search | Offline FTS across formulae+casks |
| 5 | Install analytics ranking 30/90/365d | brew info --analytics | (generated endpoint) rankings rank-all | Agent JSON |
| 6 | Per-formula analytics | brew info --analytics wget | (behavior in homebrew-pp-cli formula get) analytics block in response | — |
| 7 | Build-error analytics | formulae.brew.sh | (generated endpoint) rankings rank-all build-error | — |
| 8 | Security findings summary | formulae.brew.sh security | (generated endpoint) security | — |
| 9 | Bottle download counts | brew info --github-packages-downloads | (generated endpoint) bottles | — |
| 10 | Dependency tree (brew deps --tree) | brew CLI | homebrew-pp-cli deps | Recursive from local store, no brew |
| 11 | Reverse deps (brew uses) | brew CLI | homebrew-pp-cli uses | Full-catalog reverse deps, not just installed |
| 12 | Sync catalog locally | — | homebrew-pp-cli sync | SQLite snapshot |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|-------|--------------|------------------------|------------------|
| 1 | Side-by-side compare | compare ripgrep the_silver_searcher ack | 9/10 | hand-code | Joins formula/cask metadata, embedded install analytics, dependency counts and security findings into one row per package | Use this command to choose between alternative packages side by side. Do NOT use this command to check a whole Brewfile for problems; use 'audit' instead. |
| 2 | Brewfile / list audit | audit --brewfile ./Brewfile | 9/10 | hand-code | Resolves aliases/oldnames/old_tokens against the synced catalog and joins deprecation, replacement, conflicts and security findings; non-zero exit on findings | Use this command to check a specific set of packages (a Brewfile or named list) for problems. Do NOT use this command to browse every deprecated package in Homebrew; use 'deprecated' instead. |
| 3 | Catalog deprecations | deprecated --disabled --sort installs | 8/10 | hand-code | No endpoint lists deprecations; filters the synced catalogs and ranks by installs | Use this command to list deprecated or disabled packages across the whole catalog. Do NOT use this command to check your own Brewfile; use 'audit' instead. |
| 4 | Install-weighted impact | impact openssl@3 | 8/10 | hand-code | Recursive reverse-dependency walk over the synced catalog joined with 30d installs | Use this command to size the install-weighted blast radius of changing a library. Do NOT use this command for a plain list of dependents; use 'uses' instead. |
| 5 | Build-failure rate | build-failures --days 30d --min-installs 500 | 7/10 | hand-code | Joins build-error and install analytics for the same window into a failure rate | none |
| 6 | Momentum | trending --window 30d --vs 365d --min-installs 1000 | 6/10 | hand-code | Compares per-day install rates across two analytics windows | none |
| 7 | Versioned families | versions python | 6/10 | hand-code | Groups name@X formula families from the synced catalog with alias target, deprecation and installs | Use this command to pick a version within one name@X formula family. Do NOT use this command to compare unrelated packages; use 'compare' instead. |

Hand-code count: 9 (7 transcendence + deps + uses). Spec-emits: all generated endpoint rows.
