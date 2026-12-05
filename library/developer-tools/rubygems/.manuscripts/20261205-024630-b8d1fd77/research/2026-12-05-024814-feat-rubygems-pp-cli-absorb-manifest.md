# RubyGems CLI Absorb Manifest

Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2: recommended scope accepted, read-only keyless endpoints only; push/yank/owner add-remove/webhook/api_key/profile-me/oidc endpoints dropped (need an API key and/or mutate).

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Gem info | gems client Gems.info, gem info -r | (generated endpoint) gems get | JSON, --select, MCP tool |
| 2 | Search gems | gem search, Gems.search | (generated endpoint) gems search | page flag, JSON |
| 3 | Autocomplete names | rubygems.org web | (generated endpoint) gems autocomplete | scriptable |
| 4 | Reverse dependencies | Gems.reverse_dependencies | (generated endpoint) gems reverse-dependencies | JSON, count via --select |
| 5 | Owners of a gem | Gems.owners | (generated endpoint) gems owners | JSON |
| 6 | All versions | gem list -r --all, Gems.versions | (generated endpoint) versions list | dates, downloads per version |
| 7 | Latest version | Gems.latest_version | (generated endpoint) versions latest | one call |
| 8 | One version detail | API v2 | (generated endpoint) versions get | platform flag |
| 9 | Version file contents | API v2 contents | (generated endpoint) versions contents | no download needed |
| 10 | Versions in time window | Gems.timeframe_versions | (generated endpoint) versions timeframe | from/to flags |
| 11 | Attestations | API | (generated endpoint) attestations get | JSON |
| 12 | Total registry downloads | Gems.total_downloads | (generated endpoint) downloads total | JSON |
| 13 | Per-version downloads | Gems.downloads | (generated endpoint) downloads version | JSON |
| 14 | Gems by owner | Gems.gems(handle) | (generated endpoint) owners gems | JSON |
| 15 | Public profile | API | (generated endpoint) profiles get | JSON |
| 16 | Newest gems feed | Gems.latest | (generated endpoint) activity latest | JSON |
| 17 | Just-updated feed | Gems.just_updated | (generated endpoint) activity just-updated | JSON |
| 18 | Offline search over synced data | printing-press framework | (behavior in rubygems-pp-cli search) FTS over local store | offline |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|------------------|
| 1 | Gem health summary | health | 8/10 | hand-code | gem info + versions + owners + reverse deps + latest attestation (5 calls), computes release age, median gap, risk flags | Brief build priority 3; Users: agents asking "is this gem healthy" | Use this command to assess ONE gem by name. Do NOT use it to audit a whole project's dependencies; use 'lockfile check' instead. For download share by version line, use 'adoption'. |
| 2 | Version compare | compare | 8/10 | hand-code | v2 version + v2 contents for two versions, diff deps/files/license/ruby requirement | Brief build priority 3; workflow 2 | none |
| 3 | Blast radius | blast-radius | 8/10 | hand-code | reverse deps names, then gem info for top --limit, ranked by downloads | Brief workflow 3; gem CLI lacks rdeps | Use this command to rank a gem's dependents by impact. Do NOT use it for the plain unranked name list; use 'gems reverse-dependencies' instead. |
| 4 | Owner portfolio | portfolio | 7/10 | hand-code | owners/{handle}/gems + profile, staleness from version_created_at, totals | Brief workflow 4 | Use this command for a ranked, aggregated view of one owner's gems with staleness. Do NOT use it for the raw API list; use 'owners gems' instead. |
| 5 | Version adoption | adoption | 7/10 | hand-code | versions list grouped by version/minor/major, share of cumulative downloads | Brief workflow 1, data profile | Use this command to see which version lines still hold download share. Do NOT use it for an overall health verdict; use 'health' instead. |
| 6 | Lockfile check | lockfile check | 8/10 | hand-code | parses Gemfile.lock GEM specs, versions list per gem (capped, 10 rps): locked vs latest, ages, majors behind, yanked | Brief Users: dependency auditors | Use this command to audit every gem in a Gemfile.lock at once. Do NOT use it for a single gem's deep profile with owners and attestations; use 'health' instead. |

Stubs: none.
