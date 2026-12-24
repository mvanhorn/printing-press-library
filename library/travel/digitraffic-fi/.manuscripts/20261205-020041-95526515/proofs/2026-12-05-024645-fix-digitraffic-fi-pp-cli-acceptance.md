# Acceptance Report: digitraffic-fi

- Level: Full Dogfood (lane policy rev 2: full live matrix)
- Tests: 233/233 passed. 256 skipped by the runner:
  - Generic endpoint mirrors whose required inputs are not derivable.
  - Commands with no positional fixture.
  - `--dry-run` rows on commands that do not honour it.
  - Generator-owned local-state commands (teach, profile, learnings) that need --allow-destructive.
- Failures: none.
- Novel features: all 7 passed happy_path and json_fidelity live: board Helsinki, train 27, road-weather near 60.17,24.94, road 4, vessel 230629000, port FIHEL and disruptions Tampere. No hollow coverage.
- Fixes applied this phase: 1. The first matrix run left all 7 novel commands hollow because they had no `pp:happy-args`; the annotations were added with real public fixtures (station, train number, coordinates, road number, MMSI, LOCODE).
- Printing Press issues for retro:
  - The SKILL.md delivery section omits the spacefast sink.
  - Novel commands need hand-set pp:happy-args even when their Example already has a real positional.
- Gate: PASS
