# Phase 4.8 / 4.9 findings (SKILL review + README/SKILL/AGENTS audit)
Fixed (all):
- standings race description said "points back of the last wildcard"; now "points above or below the playoff cutline" (research.json source + fan-out).
- schedule density said "this week"; now "over the next 7 days" and default --date is the local calendar date (was /schedule/now, which could start yesterday).
- README/SKILL examples used `club-stats get mock-value mock-value mock-value`; replaced with `club-stats get TOR 20252026 2`. (generator bug: positional examples not used in Output Formats block)
- 404 hint "Run the 'list' command" (no list command exists): binary hint and README now point to `stats teams` and `players search`.
- SKILL said three --deliver sinks; four exist (spacefast added).
- README per-credential store and "credentials are kept" wording removed (keyless CLI).
- AGENTS "may mutate remote state" replaced with read-only statement; credential section annotated as not applicable.
- Duplicate players/schedule/standings groups in README/SKILL command lists merged. (generator bug: novel subcommands under existing resource emitted as a second group)
- Quick Start `players search --q matthews` now adds --active.
- roster group description dropped "and team stats".
