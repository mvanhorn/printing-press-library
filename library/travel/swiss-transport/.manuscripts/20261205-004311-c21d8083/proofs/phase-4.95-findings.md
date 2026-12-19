# Phase 4.95 local code review: swiss-transport

- Autofix summary: 20 findings autofixed in place across 2 rounds (round 1: 17 of 18, round 2: 3 of 3); no commits yet, diffs are in the working tree promoted at Phase 5.6.
- Not fixed (by design): round-1 #17, dry-run short-circuits before argument validation. This is the press convention so the verify harness can dry-run every command; it is not a correctness defect for live use.
- Round-1 #18 (dead isNumeric branch in follow.go) was already gone after the Phase 4.85 rewrite.
- Template-shape retro candidates:
  - internal/cli/promoted_fare.go: a POST with a schemaless object requestBody is emitted with no body, stdin or file flag and always sends `{}` (template command_promoted / endpoint POST path). Fixed in place with --stdin and --from/--to because the command was otherwise unusable; the generator bug stands.
  - internal/client cache: real-time GETs are cached for 5 minutes by default. Hand-written commands set c.NoCache; the generated promoted commands (stationboard, connections, trip) still cache. A spec-level x-pp-no-cache hint would be the machine fix.
- Out-of-scope retro candidates: none.
- Surface-to-user findings: none.
- Convergence outcome: findings cleared at round 2.
- Review path chosen: direct subagent dispatch (general-purpose reviewer covering correctness, security, maintainability; round 2 on sonnet). /simplify skipped under the lane time box.
