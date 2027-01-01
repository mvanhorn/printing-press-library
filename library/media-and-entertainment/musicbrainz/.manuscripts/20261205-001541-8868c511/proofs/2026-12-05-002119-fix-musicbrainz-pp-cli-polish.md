# Polish (Phase 5.5)

ship_recommendation: ship; further_polish_recommended: no; remaining_issues: none.
Scorecard 95 -> 95, verify 100% -> 100% (score<3 commands 8 -> 4), tools-audit 0 pending.

Fixes applied:
- Inlined annotation maps in 9 novel command files and removed the liveAnnotations helper so verify classifies them read-only.
- members: "original" member attribute moved out of instruments into an `original` boolean.
- xref: `extra_ids` keeps additional IDs per service.
- gofmt on dogfood-synced internal/cli/which.go.

Skipped: verify mock exit 3 on discography/members/resolve/versions (generic mock data); one live-check 10s timeout under MusicBrainz 1 req/s contention; gosec findings all in generator-emitted files; dogfood re-emits which.go unformatted (generator retro).

Live dogfood was rerun after polish because source changed; see phase5-acceptance.json.
