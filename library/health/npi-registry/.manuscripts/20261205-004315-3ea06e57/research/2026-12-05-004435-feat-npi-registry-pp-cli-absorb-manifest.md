# NPI Registry CLI Absorb Manifest

Approval: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Recommended scope accepted; read-only; nothing needing keys or paid plans. No stubs.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Look up one provider by NPI | eliotk/npi-registry-mcp-server (source), ropensci/npi npi_search(number=) | (generated endpoint) providers get | Typed exit codes, --json/--select, cached in local store |
| 2 | Search by name, org, taxonomy, city, state, zip, type, address purpose, alias | ropensci/npi npi_search, eliotk MCP search tool, npyi | (generated endpoint) providers search | Every registry filter as a flag, wildcard aware, --agent output |
| 3 | Page past 200 results up to the registry cap | ropensci/npi npi_search (auto-pages) | (behavior in npi-registry-pp-cli providers search) --skip/--limit with generated pagination | Stops at the registry cap instead of erroring |
| 4 | Flatten nested records into rows | ropensci/npi npi_flatten | npi-registry-pp-cli providers flatten | One row per provider x taxonomy x address, CSV/JSON |
| 5 | NPI check-digit validation | ropensci/npi npi_is_valid | npi-registry-pp-cli validate | Offline Luhn (80840 prefix), no API call spent |
| 6 | Human summary of a record | ropensci/npi npi_summarize | npi-registry-pp-cli providers summary | Primary taxonomy, primary location, status in one line per NPI |
| 7 | Treat 200-with-Errors envelope as failure | none (all wrappers return raw JSON) | (behavior in npi-registry-pp-cli providers search) Errors envelope maps to nonzero exit | Agents see a real error instead of empty success |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Score | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|-------|------------------------|------------------|
| 1 | Roster check | roster check | hand-code | 10/10 | Offline Luhn gate, cache-first paced lookups, and expected name/taxonomy matching in one status report | Use this command to verify a list of NPIs against expected names or taxonomies. Do NOT use this command to detect what changed in already-cached records; use 'providers diff' instead. Do NOT use it for offline check-digit-only validation; use 'validate' instead. |
| 2 | Best-match resolver | providers match | hand-code | 8/10 | Deterministic weighted ranking of registry candidates with reasons and a tie exit code | Use this command to turn a name plus partial context into one ranked NPI. Do NOT use this command to list every provider matching filters; use 'providers search' instead. |
| 3 | Record drift | providers diff | hand-code | 8/10 | Snapshot-versus-live field diff from the local store replaces the change feed the API lacks | Use this command to see what changed in providers you have already looked up. Do NOT use this command to verify a fresh roster file; use 'roster check' instead. |
| 4 | License audit | providers licenses | hand-code | 8/10 | Cross-field consistency rules over taxonomies and addresses (license vs location state, primary count) | Use this command to audit taxonomy license and state consistency. Do NOT use this command for general tabular export of a record; use 'providers flatten' instead. |
| 5 | Authorized-official reverse lookup | officials find | hand-code | 7/10 | Person-centric view of organizations by authorized official, deduped, with AO title and phone | Use this command to find organizations by the person who is their authorized official. Do NOT use this command to find organizations by organization name; use 'providers search --organization-name' instead. |

Stubs: none. Dropped: nothing required credentials or paid plans. Killed candidates are in the brainstorm audit trail.
