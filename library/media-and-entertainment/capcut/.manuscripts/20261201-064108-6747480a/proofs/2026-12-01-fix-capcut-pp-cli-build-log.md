Manifest transcendence rows: 5 planned, 5 built.

- All 12 approved command paths resolve in the built Cobra tree. The structural dogfood recognizes all five local workflow commands.
- Auth implements CapCut dynamic public-client registration, PKCE S256, a state-checked loopback callback and owner-only credential storage. The MCP client reuses the generated OAuth refresh lock.
- The real CapCut MCP lists 36 tools and returns full schemas from Go without authentication. Profile, template search, material catalog, draft fetch and estimates have real RPC implementations. OAuth consent is pending, so protected business responses are unverified.
- All five local commands passed expected-value tests through the binary using local inputs. Positive and bad-state OAuth callbacks passed with a local server under -race.
- Updated Go to 1.26.11 and mark3labs/mcp-go to 1.7.0 after govulncheck reported reachable vulnerabilities in the originally generated versions. The rescan found no reachable vulnerabilities.
- CapCut advertises no account-wide collection or stable sync cursor. The CLI accepts saved inputs for local workflows and makes no synthetic sync claim.
