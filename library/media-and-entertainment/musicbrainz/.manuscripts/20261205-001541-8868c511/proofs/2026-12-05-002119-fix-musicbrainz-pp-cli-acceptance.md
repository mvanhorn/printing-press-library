# Acceptance Report: musicbrainz

Level: Full Dogfood (runner-owned live matrix, `dogfood --live --level full --write-acceptance`)
Tests: 232/232 passed
Failures: none on the gated run.

An exploratory full run before the gate went 223/236. Its failures and fixes:
- 11 rows exit 7 on MusicBrainz 503 "web server is currently busy". CLI fix: live dogfood no longer zeroes client retries (only verify does), so a transient 503 gets the same 1s/2s/4s backoff real users get. Printing Press issue: clientMaxRetries returns 0 under dogfood, which turns ordinary 503 throttling into failures for APIs that signal rate limits with 503.
- tail (2 rows) exit 5, HTTP 400: every MusicBrainz browse needs a linked-entity MBID or a query, so a bare resource poll cannot work. CLI fix: tail command removed (it was undocumented). Printing Press issue: tail is emitted for specs whose list endpoints all require a filter.

Fixes applied: 2 (above), plus the cross-process pacer scoped to non-loopback hosts.
Printing Press issues: 2 (above).
Gate: PASS
