Acceptance Report: kraken
  Level: Full Dogfood (live, keyless public API)
  Tests: 141/141 passed (105 framework rows skipped: profile/feedback/recall/learnings positional fixtures)
  Loop 1 failures (3/131), all fixed:
    - candles: invalid pair returned [] exit 0 -> pair validated, usage error exit 2
    - public get-post-trade (bare and --json): Kraken returns EGeneral:Invalid arguments without symbol although the spec marks it optional -> --symbol required with a clear usage error
    - hollow: book depth, book impact, candles, tape -> pp:happy-args used the wrong syntax (space-separated); rewritten as pair=...;--flag=value
  Fixes applied: 3 (CLI fixes)
  Printing Press issues: 2
    - pp:happy-args with unrecognized syntax is silently ignored (no warning in verify/shipcheck)
    - spec-optional query param that the live API requires (PostTrade symbol) only surfaces in live dogfood
  Gate: PASS
