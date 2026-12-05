# OSV CLI Absorb Manifest

Decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Accepted recommended scope; all commands read-only; nothing needs keys or paid plans; no stubs.

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Get vulnerability by ID (GHSA/CVE/PYSEC/GO/RUSTSEC) | StacklokLabs/osv-mcp get_vulnerability | (generated endpoint) vulns get | --json/--select, cached locally for offline search |
| 2 | Query vulns for package@version | osv-mcp query_vulnerability; osv-scanner | (generated endpoint) query (POST /v1/query) | package/ecosystem/version/purl/commit flags, read-only MCP |
| 3 | Query vulns by commit hash | osv.dev API docs | (behavior in osv-pp-cli query) --commit flag | same command, no separate tool |
| 4 | Batch query up to 1000 packages | osv-mcp query_vulnerabilities_batch; depup-cli | (generated endpoint) querybatch | JSON body from file/stdin, next_page_token pagination |
| 5 | Lockfile scan | osv-scanner scan source | osv-pp-cli scan | pure parse, no project tooling executed |
| 6 | Determine C/C++ library version from file hashes | osv.dev v1experimental | (generated endpoint) determineversion | read-only |
| 7 | Ubuntu binary-to-source mapping | osv.dev v1experimental | (generated endpoint) binary-to-source | read-only |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|-------|--------------|------------------------|------------------|
| 1 | Fix plan | fixes | 9/10 | hand-code | Joins scan results with hydrated affected ranges and per-ecosystem version ordering to give one minimum safe version per package; no endpoint returns it | Use this to get the minimum safe upgrade target for every vulnerable dependency in one or more lockfiles. Do NOT use it to compare two specific versions of one package; use 'bump-check'. For raw vuln listings use 'scan'. |
| 2 | Severity gate | gate | 8/10 | hand-code | Threshold exit codes from database_specific.severity or CVSS v3 base score, with expiring ignores | Use this in CI to pass or fail a build at a severity threshold, with expiring ignores. Do NOT use it to browse findings; use 'scan'. For upgrade targets use 'fixes'. |
| 3 | Lockfile diff | diff | 7/10 | hand-code | Two lockfiles in one querybatch, set-differenced into introduced/resolved/unchanged | Use this to see which vulns a lockfile change adds or removes, for example base branch vs PR. Do NOT use it for a single lockfile; use 'scan' or 'gate'. |
| 4 | Exposure sweep | exposed | 7/10 | hand-code | Alias resolution plus multi-lockfile scan plus ID/alias join answers "am I affected by CVE-X" | none |
| 5 | Upgrade check | bump-check | 6/10 | hand-code | One querybatch with from/to versions split into fixed-by-bump and still-present | Use this to check one package's specific upgrade before making it. Do NOT use it on lockfiles; use 'fixes' to find the safe target for every dependency. |

Killed: explain, drift, sarif, identify, cache search, rollup, cvss (see brainstorm file).
