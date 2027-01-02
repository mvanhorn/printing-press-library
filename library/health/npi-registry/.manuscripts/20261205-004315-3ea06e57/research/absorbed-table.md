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
