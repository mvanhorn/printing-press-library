# CapCut authenticated verification

Date: December 1, 2026, Mexico Central time.

- The direct OAuth PKCE registration succeeded. The CapCut sign-in page loaded with HTTP 200 in Chrome.
- The Chrome handoff timed out. The local callback receiver expired without an authorization result, and the diagnostic tab was closed. A token was never obtained.
- The final CLI verified the CapCut MCP metadata and all 36 live tool names over the network. The five local production workflows passed sample-output review with independent fixtures.
- Pending: authorized account profile, template search and poll, material search, credit estimate, and an approved existing session ID for draft reads. The account or client restrictions on protected RPCs are still unverified. Promotion is held at the live testing gate.

## OAuth retry

At 2026-12-01 15:09:26 CST, the printed CLI registered a fresh OAuth client and served the loopback callback. Chrome loaded the CapCut sign-in page with HTTP 200. The same authorization was made available in the T3 authorization card. The CLI exited with auth status 4 at its callback deadline. No account credentials were stored. The Chrome tab created for this attempt was closed.

## OAuth retry in Ardia

At 2026-12-07 18:59:06 CST the CLI reached its OAuth callback deadline and exited with auth status 4. Ardia had opened the CapCut sign-in screen and reported the tab active. The CLI reported no authenticated account after the attempt. The task tab was closed.
The unauthenticated public endpoint returned 50 tools, server v1.15.18. The seven approved RPCs were public in schema discovery and the comparison found no changes to their required input or output fields. Protected operations remain unverified.

## Successful OAuth and authenticated checks on December 8, 2026

CapCut returned the authorization to the CLI and persisted the grant with scope `capcut:mcp`. Its access token expires at 10:04:27 a.m. Central time on December 11, 2026.

- `account status` returned the signed-in CapCut profile.
- `templates find` returned two matching templates. A separate `templates find --wait=false` returned a real search ID, and `templates status --wait` retrieved two results using that ID.
- `materials find --type filter` returned two filters.
- `credits estimate` returned a valid integer estimate without starting a generation.
- `drafts get` requires an existing test draft session ID. The current MCP catalog has no API to list draft sessions. The approved scope is read-only for drafts, so no draft session was created for testing.

[Authenticated test results](capcut-protected-checks-2026-12-08.json) retain result shapes and counts. [The automated matrix](capcut-dogfood-2026-12-08.json) also covers command help, JSON output, and isolated local workflows.

The automated matrix passed all 84 tests executed in the first authenticated run. It skipped 53 rows, including direct fixture resolution for `drafts get`. All five local workflows ran with packaged examples.

## Authorized draft session read on December 8, 2026

The operator authorized one empty CapCut draft session. CapCut issued a session ID with no editing project supplied. The shipping binary ran `drafts get` and returned exit 0, the same session ID, a package ID and an empty `stdraft_json` field as expected for a session with no edit. This verifies authenticated retrieval of an empty draft session. The fixture had no project and no media. The published MCP tool catalog offered no session-close or delete operation.

[Empty draft session proof](capcut-draft-session-2026-12-08.json)
