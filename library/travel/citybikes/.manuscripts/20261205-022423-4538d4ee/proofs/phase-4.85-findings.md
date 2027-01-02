# Phase 4.85 output review

status: WARN

Sampled: nearest, networks find, summary, trip, history (scorecard --live-check, 5/5 pass).

Findings:
- format-bugs (warning): station timestamps in nearest/stations output pass through the API's "2026-12-05T10:44:36.673879+00:00Z" (offset plus Z), which strict RFC3339 parsers reject. Fix: emit normalized RFC3339 UTC. Status: fixed (see build log).
