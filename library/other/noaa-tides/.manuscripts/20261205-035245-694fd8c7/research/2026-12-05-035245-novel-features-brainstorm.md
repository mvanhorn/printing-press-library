# Novel features brainstorm (subagent a107ee62a75d64009, 2026-12-05)

## Customer model
- P1 low-tide kayaker/tidepooler: weekly "which mornings have water below X ft and for how long"; hilo table only gives turning points.
- P2 bay sailor: before each sail "next slack, how long below 0.5 kt, what follows"; max_slack gives instants not windows.
- P3 coastal engineer: after events "surge residual, did we cross minor flood"; hand-chunks 31-day limit and subtracts series in pandas.
- P4 harbor operator / agent: daily "what is it doing right now" and "low tide near X tomorrow"; needs station ID lookup plus 4-6 product calls.

## Candidates (pre-cut)
C1 tides window (keep), C2 currents slack (keep), C3 surge (keep), C4 conditions (keep), C5 flood outlook (keep), C6 tides near (keep), C7 tides extremes, C8 datum convert, C9 trend, C10 export, C11 offline harmonic predict, C12 stations coverage, C13 tides table, C14 conditions --watch, C15 fishing score.

## Survivors and kills
### Survivors
| # | Feature | Command | Score | Buildability | Persona |
|---|---|---|---|---|---|
| 1 | Tide threshold windows | tides window <station> --below <ft> --days 7 | 9/10 | hand-code | P1 |
| 2 | Slack-water windows | currents slack <station> --max-speed 0.5 --days 3 | 9/10 | hand-code | P2 |
| 3 | Surge residual | surge <station> --begin --end | 9/10 | hand-code | P3 |
| 4 | Conditions snapshot | conditions <station> | 8/10 | hand-code | P4 |
| 5 | Flood outlook | flood outlook <station> --days 14 | 7/10 | hand-code | P3/P4 |
| 6 | Nearest-place tide answer | tides near <lat> <lon> --date tomorrow | 9/10 | hand-code | P4/P1 |

### Killed candidates
| Feature | Kill reason | Closest sibling |
|---|---|---|
| C7 extremes | monthly use, no backing | tides window |
| C8 datum convert | occasional use; stations datums shows offsets | surge |
| C9 trend | NOAA publishes trends | flood outlook |
| C10 export | chunking already absorbed | surge |
| C11 offline predict | reimplements API | tides window |
| C12 coverage | wrapper | tides near |
| C13 tide table | formatting only | currents slack |
| C14 watch | scope creep | conditions |
| C15 fishing score | unverifiable model | tides window |
