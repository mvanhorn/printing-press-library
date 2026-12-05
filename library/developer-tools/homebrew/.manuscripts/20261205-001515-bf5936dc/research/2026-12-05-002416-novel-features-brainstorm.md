## Customer model

**1. Agent picking a package (Claude Code or Codex in a CI container)**
- Today (without this CLI): The agent either guesses a formula name from training data or runs `brew info`. That fails on Linux runners and in containers where brew isn't installed. The other route is fetching formulae.brew.sh pages one at a time and parsing HTML or 33 MB JSON blobs.
- Weekly ritual: Dozens of times a week the agent has to answer "which tool do I install for X, is it maintained, what does it pull in". It also has to justify the pick to the user in a sentence.
- Frustration: No single call returns version, popularity, deprecation state and dependency weight together in compact JSON. Old names and aliases (an `oldnames` rename, a `python` vs `python@3.12` alias) make it recommend dead names.

**2. Priya, macOS developer rebuilding a laptop from a Brewfile**
- Today (without this CLI): She opens formulae.brew.sh tabs for ripgrep, ag and ack, or iterm2, wezterm and ghostty. She eyeballs install counts and only learns a package was deprecated when `brew bundle` warns or fails.
- Weekly ritual: She tweaks dotfiles and the Brewfile, tries a new tool someone recommended, and every so often does a full new-machine setup.
- Frustration: Comparing alternatives means one browser page per package. Install counts sit on separate analytics pages with comma-string numbers. She can't tell which python@ or node@ to pin, or which Brewfile lines are renamed or disabled, until something breaks.

**3. Marcus, platform/security engineer auditing a team Brewfile**
- Today (without this CLI): He greps the team Brewfile and runs `brew info` per line on his own machine. He checks the security page by hand. To plan an openssl@3 migration he runs `brew uses --installed`, which only sees what is installed locally.
- Weekly ritual: A weekly hygiene pass over the shared Brewfile and CI images. When a CVE lands he asks who is affected, and before a library migration he sizes the blast radius.
- Frustration: Deprecation, disable dates, replacements, renames, conflicts and open security findings live in different fields and pages. Reverse dependencies don't show how many real installs sit behind each dependent.

**4. Dana, Homebrew contributor and maintainer of a dozen formulae**
- Today (without this CLI): She checks the analytics pages for her formulae one by one and the build-error ranking separately. She compares 30d and 365d numbers in her head.
- Weekly ritual: She triages build failures after bumps and watches whether her formulae are growing or declining, and which siblings are deprecated.
- Frustration: Build-error counts are raw numbers with no denominator, so a popular formula looks worse than a fragile niche one. Nothing shows momentum (30d rate vs 365d rate).

## Candidates (pre-cut)

| # | Name | Command | Description | Persona | Source | Long Description | Inline kill/keep |
|---|------|---------|-------------|---------|--------|------------------|------------------|
| 1 | Side-by-side compare | `compare ripgrep the_silver_searcher ack` | One table for N formulae or casks: version, license, installs 30/90/365d, on-request ratio, build-error rate, transitive dep count, deprecated/disabled, open security findings, bottle platforms | Agent, Priya | (a)(c) | Use this command to choose between alternative packages side by side. Do NOT use this command to check a whole Brewfile for problems; use 'audit' instead. | Keep. Mechanical join, no LLM. |
| 2 | Brewfile / list audit | `audit --brewfile ./Brewfile` or `audit wget node@18` | Flags deprecated or disabled entries (with replacement and date), renamed entries (oldnames/old_tokens/aliases resolved to the current name), open security findings, conflicts_with pairs inside the set, and unknown names. Exits non-zero on findings. | Marcus, Priya, Agent | (a)(b)(c) | Use this command to check a specific set of packages (a Brewfile or named list) for problems. Do NOT use this command to browse every deprecated package in Homebrew; use 'deprecated' instead. | Keep. Reads a local file plus the synced store. |
| 3 | Catalog deprecations | `deprecated --disabled --since 90d --sort installs` | All deprecated/disabled formulae and casks with reason, date and replacement_formula/cask, ranked by 30d installs | Marcus, Dana | (b) | Use this command to list deprecated or disabled packages across the whole catalog. Do NOT use this command to check your own Brewfile; use 'audit' instead. | Keep. |
| 4 | Name resolver | `resolve python` | Maps an alias, oldname or old_token to its current name | Agent | (b) | none | Thin. Folded into audit and compare name resolution. |
| 5 | Install-weighted impact | `impact openssl@3` | Transitive reverse deps of a formula, each with 30d installs, summed into total installs behind the library, plus how many dependents are deprecated | Marcus, Dana | (c) | Use this command to size the install-weighted blast radius of changing a library. Do NOT use this command for a plain list of dependents; use 'uses' instead. | Keep. Leverage over absorbed `uses`. |
| 6 | Dependency footprint | `footprint ffmpeg` | Transitive dep count, which deps are deprecated or have security findings, keg-only deps | Agent, Marcus | (c) | none | Overlaps compare (dep count) and audit (dep risk). |
| 7 | Risk card | `risk wget` | One-package risk summary: deprecation, security, build-error rate, license | Agent | (a)(c) | none | Same as `audit` with one argument. |
| 8 | Momentum | `trending --window 30d --vs 365d --min-installs 1000` | Ranks formulae and casks by the ratio of their per-day 30d install rate to their 365d rate (rising and falling) | Dana, Priya | (c) | none | Keep. Mechanical ratio over synced rankings. |
| 9 | Build-failure rate | `build-failures --days 30d --min-installs 500` | build-error count divided by install count per formula, ranked by rate rather than raw count | Dana | (c) | none | Keep. Join of two analytics categories. |
| 10 | Versioned families | `versions python` | Lists every `python@X` family member and the unversioned alias target, each with stable version, deprecated/disabled date and installs 30/365d | Priya, Agent | (b) | Use this command to pick a version within one `name@X` formula family. Do NOT use this command to compare unrelated packages; use 'compare' instead. | Keep. |
| 11 | Popularity-ranked pick | `pick "json processor"` | FTS match on desc, drops deprecated entries, ranks by on-request installs | Agent | (a)(c) | Use this command to... (overlaps search) | Borderline. Overlaps absorbed search plus compare. |
| 12 | Cask macOS compatibility | `cask-compat --macos 13` | Casks whose depends_on.macos excludes a given macOS | Priya | (b) | none | Niche, rare use. |
| 13 | Library vs tool ratio | `leaf-ratio` | install_on_request/install ratio to spot libraries pulled in as deps | Dana | (b) | none | A column, not a command. Fold into compare. |
| 14 | License audit | `licenses --brewfile ./Brewfile` | License of every package and transitive dep | Marcus | (c) | none | Folds into audit as a column or flag. |
| 15 | Bottle availability | `bottles jq` | Bottle platforms (arm64_sonoma, x86_64_linux) per formula | Agent | (b) | none | Thin field read. Column in compare. |
| 16 | Install-weighted security exposure | `exposure --severity critical` | Open security findings ranked by 30d installs | Marcus | (c) | none | Overlaps the absorbed security endpoint plus audit/impact. |

## Survivors and kills

Pass 3 answers per survivor:

- compare
  1. Weekly use: yes. It is the agent's default pre-install check and Priya's tool shootouts.
  2. Wrapper vs leverage: leverage. It joins formula, cask, analytics and security for N names.
  3. Transcendence: local SQLite cross-entity join plus agent-shaped one-row-per-package JSON.
  4. Sibling kill: absorbs leaf-ratio, bottles and footprint's dep count.
  5. Buildability: hand-code.
  6. Long description: valid, points to `audit`.
- audit
  1. Weekly use: yes. Marcus runs his weekly hygiene pass with it, and CI can gate on its non-zero exit.
  2. Wrapper vs leverage: leverage. It combines Brewfile parsing, name resolution, deprecation, security and conflicts.
  3. Transcendence: Homebrew-specific patterns (oldnames, old_tokens, replacement_formula, conflicts_with) joined with security.
  4. Sibling kill: absorbs resolve, risk, licenses (as `--license` column) and exposure.
  5. Buildability: hand-code.
  6. Long description: valid, points to `deprecated`.
- deprecated
  1. Weekly use: Marcus and Dana, weekly to monthly.
  2. Wrapper vs leverage: leverage. No endpoint lists deprecations. It filters bulk catalogs and joins installs.
  3. Transcendence: Homebrew-specific deprecation and replacement pattern from local SQLite.
  4. Sibling kill: none.
  5. Buildability: hand-code.
  6. Long description: valid, points to `audit`.
- impact
  1. Weekly use: per migration or CVE. Marcus and Dana use it often enough.
  2. Wrapper vs leverage: leverage over `uses`. It adds a recursive walk plus install weighting.
  3. Transcendence: cross-entity join of the dep graph and analytics.
  4. Sibling kill: absorbs exposure's install-weighting idea for libraries.
  5. Buildability: hand-code.
  6. Long description: valid, points to the absorbed `uses`.
- trending
  1. Weekly use: Dana and Priya, weekly.
  2. Wrapper vs leverage: leverage. It computes ratios across two synced analytics windows.
  3. Transcendence: local computation the analytics pages don't offer.
  4. Sibling kill: none.
  5. Buildability: hand-code.
  6. Long description: none.
- build-failures
  1. Weekly use: Dana, after every bump cycle.
  2. Wrapper vs leverage: leverage. It joins build-error and install rankings to produce a rate.
  3. Transcendence: cross-category join on local SQLite.
  4. Sibling kill: none.
  5. Buildability: hand-code.
  6. Long description: none.
- versions
  1. Weekly use: Priya and the agent, whenever pinning python@, node@, postgresql@ or openssl@.
  2. Wrapper vs leverage: leverage. Family grouping, alias resolution and installs across many formulae.
  3. Transcendence: Homebrew-specific versioned-formula pattern from local SQLite.
  4. Sibling kill: none.
  5. Buildability: hand-code.
  6. Long description: valid, points to `compare`.

### Survivors

All survivors declare `// pp:data-source local` and call hintIfUnsynced/hintIfStale.

| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|------------------|
| 1 | Side-by-side compare | `compare ripgrep the_silver_searcher ack` | 9/10 | hand-code | Uses synced formulae/casks tables (versions.stable, license, deps, deprecated, bottle platforms), analytics install/install-on-request/build-error rankings and security current to compute one comparison row per resolved name, with no external dependencies | Brief Top Workflow 3 ("compare alternatives (fd vs find, ripgrep vs ag)"); Users list (macOS developer comparing ripgrep vs ag vs ack, iterm2 vs wezterm vs ghostty; agent needs compact JSON on versions, deps, popularity) | Use this command to choose between alternative packages side by side. Do NOT use this command to check a whole Brewfile for problems; use 'audit' instead. |
| 2 | Brewfile / list audit | `audit --brewfile ./Brewfile` / `audit wget node@18` | 9/10 | hand-code | Parses `brew`/`cask` lines from a local Brewfile, resolves aliases/oldnames/old_tokens against synced formulae/casks, then reports deprecated/disabled with replacement and date, open findings from security current, in-set conflicts_with pairs and unknown names, exiting non-zero on findings, with no external dependencies | Brief Users ("platform/security engineer auditing a team Brewfile: deprecated or disabled formulae, open CVE findings"); Top Workflow 5 (risk check with replacements and security findings) | Use this command to check a specific set of packages (a Brewfile or named list) for problems. Do NOT use this command to browse every deprecated package in Homebrew; use 'deprecated' instead. |
| 3 | Catalog deprecations | `deprecated --disabled --since 90d --sort installs` | 8/10 | hand-code | Filters synced formulae and casks on deprecated/disabled, deprecation_date/disable_date and replacement_formula/cask, joined with 30d install rankings for ordering, with no external dependencies | Brief Top Workflow 5 ("deprecated/disabled packages with replacements"); Build Priority 3 ("deprecated list with replacements") | Use this command to list deprecated or disabled packages across the whole catalog. Do NOT use this command to check your own Brewfile; use 'audit' instead. |
| 4 | Install-weighted impact | `impact openssl@3` | 8/10 | hand-code | Recursively walks reverse dependencies in the synced formulae table and joins each dependent to its 30d install count and deprecation state, summing installs behind the library, with no external dependencies | Brief Users ("what depends on a library (openssl@3) before a migration"); Top Workflow 4 (reverse deps) | Use this command to size the install-weighted blast radius of changing a library. Do NOT use this command for a plain list of dependents; use 'uses' instead. |
| 5 | Build-failure rate | `build-failures --days 30d --min-installs 500` | 7/10 | hand-code | Joins the synced build-error and install analytics rankings for the same window to compute build-error/install rate per formula, ranked by rate, with no external dependencies | Brief Users ("Homebrew contributor tracking install trends and build-error rates"); Top Workflow 3 ("build-error rate") | none |
| 6 | Momentum | `trending --window 30d --vs 365d --min-installs 1000` | 6/10 | hand-code | Compares per-day install rates from synced 30d and 365d (or 90d) install/cask-install rankings to rank rising and falling packages, with no external dependencies | Brief Users (contributor "tracking install trends"); Top Workflow 3 ("installs over 30/90/365d") | none |
| 7 | Versioned families | `versions python` | 6/10 | hand-code | Groups synced formulae whose name matches `<base>@*` plus the unversioned alias target, listing versions.stable, deprecated/disabled dates and 30d/365d installs per member, with no external dependencies | Brief Users (macOS developer wants to know what's deprecated or renamed); Data Layer (aliases in FTS) | Use this command to pick a version within one `name@X` formula family. Do NOT use this command to compare unrelated packages; use 'compare' instead. |

Scores (Domain Fit / User Pain / Build Feasibility / Research Backing):

| Command | Domain Fit | User Pain | Build Feasibility | Research Backing | Score |
|---------|-----------|-----------|-------------------|------------------|-------|
| compare | 3 | 3 | 2 | 1 | 9 |
| audit | 3 | 3 | 2 | 1 | 9 |
| deprecated | 3 | 2 | 2 | 1 | 8 |
| impact | 3 | 2 | 2 | 1 | 8 |
| build-failures | 2 | 2 | 2 | 1 | 7 |
| trending | 2 | 2 | 1 | 1 | 6 |
| versions | 2 | 2 | 2 | 0 | 6 |

trending's Build Feasibility is 1 because the store must keep rankings for several windows per category.

### Killed candidates

| Feature | Kill reason | Closest surviving sibling |
|---------|-------------|---------------------------|
| Name resolver (`resolve`) | Thin lookup of alias/oldname fields with no standalone weekly use. Name resolution is built into audit and compare. | audit |
| Dependency footprint (`footprint`) | Transitive dep count is a compare column, and dependency risk is covered by audit. A separate command would split agent tool choice. | compare |
| Risk card (`risk`) | Same as `audit <name>` with a single argument. | audit |
| Popularity-ranked pick (`pick`) | Overlaps the absorbed search (FTS) and compare (ranking). Agent tool-choice confusion with search. | compare |
| Cask macOS compatibility (`cask-compat`) | Niche and rarely used. The depends_on.macos field shows up in compare output for casks. | compare |
| Library vs tool ratio (`leaf-ratio`) | A single computed column, not a workflow. | compare |
| License audit (`licenses`) | Folded into audit as a `--license` column. Not worth its own command. | audit |
| Bottle availability (`bottles`) | Thin read of one field, already covered by the absorbed formula get and shown as a compare column. | compare |
| Install-weighted security exposure (`exposure`) | Thin re-sort of the absorbed security current endpoint. Per-set exposure is covered by audit, per-library by impact. | audit |
