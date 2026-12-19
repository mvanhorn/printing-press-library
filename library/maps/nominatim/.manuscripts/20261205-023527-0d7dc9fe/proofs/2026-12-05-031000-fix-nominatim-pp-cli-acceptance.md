# Phase 5 acceptance: nominatim-pp-cli

- Level: full live matrix against https://nominatim.openstreetmap.org (no auth)
- Verdict: PASS. 106 run, 106 passed, 0 failed, 90 skipped/unverified. 5 novel features checked.
- Runs were serial. The client clamps to 1 req/s on the public host and a cross-process pacer keeps back-to-back processes at 1 req/s too. Responses are cached for 24h, as the OSMF policy asks.
- Skips break down as framework commands (teach, recall, export, learnings, local-data, mutating/destructive paths) and non-id positionals without happy-args. None of them are Nominatim API endpoints.
- No PII in this report. The live queries used public landmarks: Eiffel Tower, Louvre Museum, and Portland and Sydney coordinates.
- Marker: phase5-acceptance.json (status pass, source fingerprint recorded).
- Decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
