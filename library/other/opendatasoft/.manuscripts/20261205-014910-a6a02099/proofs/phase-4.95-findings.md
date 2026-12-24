# Phase 4.95 local code review findings (opendatasoft)

Review path chosen: direct subagent dispatch (one general-purpose reviewer covering correctness, security, maintainability) over the hand-written files in internal/cli.

Autofix summary: 9 findings autofixed in place in round 1 (across credential/header leak to non-configured portals and TLS-config check, across portal dedupe, has-field scan cap at the 10000-row offset ceiling and partial-results on later-page failure, has-field empty message wording, check treats only HTTP 400 as an invalid-query report, check documents exit 0 on invalid queries, near NaN guard, near dead nil check). No commits yet; the CLI is pre-publish.

Accepted as-is: the static identifier pass skips ODSQL keywords such as date/all/geom, so a misspelled column named like a keyword gets no static suggestion; the live probe still reports it.

Template-shape retro candidates: none. Out-of-scope retro candidates: none.

Convergence outcome: findings cleared at round 1 (fixes verified by go vet, unit tests, and live spot checks).

Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
