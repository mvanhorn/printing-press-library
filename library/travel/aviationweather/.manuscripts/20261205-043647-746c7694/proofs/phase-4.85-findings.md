# Phase 4.85 agentic output review: aviationweather-pp-cli

Status: WARN (1 finding, fixed in place)

- --min filtered in opposite directions: categories meant "this category or worse", alternates meant "this category or better". Fix: categories flag renamed to --at-or-below (output key at_or_below), help text on both commands now states the direction with an example; research.json, README.md and SKILL.md recipes updated.
- Reviewer noted crosswind and trend hitting the 10s sampler cap: upstream AWC latency (about 10s on uncached TAF/PIREP origin queries). crosswind now fetches airport and METAR concurrently.

Decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
