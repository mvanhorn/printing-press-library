# Phase 4.95 local code review: piloterr-pp-cli

Review path chosen: direct subagent dispatch (correctness, security, maintainability), plus a docs accuracy reviewer for phases 4.8/4.9.

Autofix summary: 37 findings in round 1, 21 in round 2 and 18 (all low) in round 3, autofixed in place across 3 rounds (no git history in the working dir; each round's reviewers checked the previous fixes).

## Template-shape retro candidates

- internal/client/client.go maskError (around line 2942), medium: transport errors (`*url.Error`) printed the full request URL with its query string. The API key is masked, but other query values (S3 keys, proxy credentials) were not. Patched locally by redacting the query of a `*url.Error`; the template should do the same for every printed CLI.
- Generated SKILL/README command reference: summaries are cut at the first dot even inside a domain ("Realtor.", "Walmart.", "`guideflow."), group headers say "Manage <x>" for read-only groups, and credit costs appear only when the spec text has them. Rewritten locally; the splitter and header wording belong to the generator.
- Global `--max-age` collides with a natural per-command name; novel commands use `--reuse`.
- dogfood host-provenance treats dotted JSON paths ("location.city") as hostnames; novel code uses slash paths.
- verify-skill's static flag scanner misses flags declared through a helper taking pointers; flag declarations were inlined.

- internal/cli/helpers.go classifyAPIError hint, low: the API response body is passed as a format string, so a body with % characters prints `%!A(MISSING)` noise. Left as generated.
- internal/client/client.go terminal-refusal error (around line 2258), nit: the sentinel text is printed twice ("refusing ...: refusing ..."). Left as generated.
- internal/client/client.go response cache (writeCacheWithHeaders, about line 1279), low: typed endpoint commands cache response bodies on disk (0600, 5-minute TTL) even when the call carried secret params such as S3 keys. Novel commands use GetNoCache. Left as generated.

## Out-of-scope retro candidates

None.

## Surface-to-user findings

None: no fix needed a scope or design tradeoff.

Convergence outcome: stopped at round 3, the cap. The 18 low findings from round 3 were fixed and covered by tests (mock-server tests for withheld secret errors, the batch cap with stored answers, history --errors) but not re-reviewed, since the 3-round cap was reached. None are outstanding.

/simplify: not run separately; three maintainability review rounds covered duplication and dead code.
