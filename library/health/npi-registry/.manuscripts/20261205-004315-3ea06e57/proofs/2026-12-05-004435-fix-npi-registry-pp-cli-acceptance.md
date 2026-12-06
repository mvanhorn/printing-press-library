Acceptance Report: npi-registry
  Level: Full Dogfood (live, keyless public API)
  Tests: 118/118 passed, 0 failed, 100 skipped (framework rows: error_path with no positional, local-only/mutating framework commands without --allow-destructive, generic positional commands without fixtures). All 5 novel features checked, no hollow features.
  Failures: none on the final run.
  Fixes applied: 15
    - CLI fix: registry Errors envelope (HTTP 200) mapped to exit 5 with the registry message; never cached
    - CLI fix: providers flatten first example no longer uses --csv (dry_run_json parse)
    - CLI fix: roster check happy-args via --npis, so it is not hollow
    - CLI fix: --cache-ttl 0 now always looks up live (roster, summary, flatten)
    - CLI fix: match/officials stop at the registry skip cap (1000) and dedupe pages
    - CLI fix: roster --max counts failed live attempts; stale cache past the cap reported as skipped-max
    - CLI fix: summary exit codes 2/3/5/7 by cause; diff rate limits exit 7
    - CLI fix: invalid NPIs rejected before any request in flatten/licenses
    - CLI fix: --name no longer overrides --first; blank match criteria score nothing
    - CLI fix: roster line numbers are file lines; header aliases (NPI Number)
    - CLI fix: licenses --cached reports meta.source local
    - CLI fix: README/SKILL/MCP intents narrative and command reference corrections
  Printing Press issues: 7
    - No spec field for HTTP-200 error envelopes; client patched by hand
    - Non-syncable API still gets a no-op sync; dogfood warns defaultSyncResources empty
    - Dead helpers in generated helpers.go (hasChangedLocalFlags, requiredInputWaived, retainCLIQueryParams)
    - shipcheck validate-narrative runs the stale staged binary before the scorecard leg rebuilds it
    - scorecard --live-check flags mcp:read-only commands that write a local cache as needing --allow-destructive
    - Boilerplate docs: mock-value placeholder, list troubleshooting line, credential wording for no-auth, Three sinks missing spacefast, duplicate providers heading, hand-built commands missing from the command reference
    - flags.agentSource is computed before RunE, so a runtime cache-only mode cannot report local without overriding it
  Gate: PASS
