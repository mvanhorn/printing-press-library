# Phase 4.95 local code review
Review path: direct subagent dispatch (correctness, security, maintainability in one reviewer), 2 rounds.
Autofix summary: round 1: 19 findings (3 high, 10 medium, 6 low), all in-scope ones fixed except L6 (mcp:read-only on commands that write only the local cache; accurate for the remote API). Round 2: 4 findings, all fixed. Findings cleared at round 2 (fixes re-tested live).

## Template-shape / out-of-scope retro candidates
- internal/client/client.go cacheKeyFor: cache key uses BaseURL with {apikey} unresolved, so free-key and premium-key responses share cache entries for 5 minutes. Hand commands use GetNoCache; generated endpoint commands are still affected.
- internal/store/store.go mergeKeepRicherValue: Upsert keeps old values where new data has null; unsafe for APIs where null means cleared. Hand commands replace rows; generated sync still merges.
- internal/cli/helpers.go syncScopeTemplateVars: credential template vars are stored in plain text in sync_state.scope_key; emptied here by hand.
- x-path-template-env-vars env name ignored when the placeholder is a server variable with a default (generated THESPORTSDB_APIKEY instead of THESPORTSDB_API_KEY).
- No hook to register extra secrets for masking; the premium-key mask is a hand edit in client.go.

## Surface-to-user findings
none
