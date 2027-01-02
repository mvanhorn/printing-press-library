# deps.dev CLI Absorb Manifest

Gate decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Accepted the recommended scope in full: every row is read-only and keyless; nothing needs paid plans or credentials; no stubs.

Sources surveyed: edoardottt/depsdev (Go CLI, 72 stars), Pipeworx deps-dev MCP (hosted, 50 calls/day anon), depsdev / pydepsdev (PyPI wrappers), franoliveto/insights (Go module), google/deps.dev api/v3/api.proto (spec source).

## Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Package info + version list | edoardottt/depsdev package | (generated endpoint) packages get | correct escaping of scoped npm / Go / Maven names, --json/--select, local cache |
| 2 | Version detail (licenses, advisories, links) | edoardottt/depsdev package <v> | (generated endpoint) versions get | same |
| 3 | Requirements | edoardottt/depsdev reqs | (generated endpoint) versions requirements | same |
| 4 | Resolved dependency graph | edoardottt/depsdev deps | (generated endpoint) versions dependencies | same |
| 5 | Graphviz dependency graph | edoardottt/depsdev graph | deps-dev-pp-cli graph | DOT and mermaid output |
| 6 | Project info + scorecard | edoardottt/depsdev project, Pipeworx MCP | (generated endpoint) projects get | keyless, no daily cap |
| 7 | Project package versions | edoardottt/depsdev packages | (generated endpoint) projects package-versions | same |
| 8 | Advisory lookup | edoardottt/depsdev advisory | (generated endpoint) advisories get | same |
| 9 | Query by name/hash | edoardottt/depsdev query | (generated endpoint) query query | same |
| 10 | Offline search over looked-up entities | Printing Press framework | (behavior in deps-dev-pp-cli search) FTS over cached rows | offline |

## Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|-------|--------------|------------------------|------------------|
| 1 | Transitive advisory audit | audit | 10/10 | hand-code | Joins GetDependencies + per-node GetVersion + GetAdvisory; osv-scanner needs a lockfile | Use this command for vulnerabilities across the full resolved dependency graph. Do NOT use it for a single-package go/no-go summary; use 'vet' instead. Do NOT use it for license inventory; use 'licenses' instead. |
| 2 | Keyless scorecard with package resolution | scorecard | 9/10 | hand-code | Resolves package -> project then worst-first checks with threshold exit; scorecard CLI needs GITHUB_TOKEN | Use this command for per-check OpenSSF Scorecard detail. Do NOT use it for an overall package verdict; use 'vet' instead. |
| 3 | One-shot package verdict | vet | 8/10 | hand-code | Joins package + version + project in one row per package | Use this command for a quick go/no-go on one or more packages themselves. Do NOT use it for transitive vulnerabilities; use 'audit' instead. Do NOT use it for per-check scorecard detail; use 'scorecard' instead. |
| 4 | Version dependency diff | compare | 8/10 | hand-code | Diffs two resolved graphs plus advisory deltas | Use this command to see what changes between two versions of the same package. Do NOT use it to find a version with no advisories; use 'upgrade' instead. |
| 5 | Nearest clean version | upgrade | 8/10 | hand-code | Bounded probe over newer versions for zero advisories | Use this command to find the nearest version that clears advisories. Do NOT use it to diff two known versions; use 'compare' instead. |
| 6 | Graph license inventory | licenses | 7/10 | hand-code | Graph fan-out grouped by SPDX family with deny exit | Use this command for license compliance across the full graph. Do NOT use it for vulnerabilities; use 'audit' instead. |
| 7 | Identify artifact by hash | identify | 7/10 | hand-code | Local hashing + base64 + Query by hash + GetVersion | none |
| 8 | CVE blast radius over cached graphs | affected | 6/10 | hand-code | Local join over graphs cached by audit/licenses/compare | Use this command to find which already-audited packages contain an advisory. Do NOT use it for a fresh live scan; use 'audit' instead. |

Hand-code commitment: 8 of 8 novel features (plus `graph` absorbed row) are hand-code.
