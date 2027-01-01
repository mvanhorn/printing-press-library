# Phase 4.95 local code review (opendota)
Fixed:
1. Novel live commands returned raw client errors (404 exited 1): wrapped via wrapNovelAPIErrors -> classifyAPIErrorOnly.
2. team-form substring match could blend several teams: now refuses with a usage error listing candidates.
3. team-form advised --max-pages, which does not page /proMatches: hint now points to pro-matches --less-than-match-id.
4. Live/sampled endpoints were cached and stored: live strategy + NoCache (patch record opendota-live-endpoints-bypass-cache-and-store).
5. ratio rounding of negatives: math.Round.
6. termSafe now also strips Unicode Cf (bidi overrides, zero-width).
7. meta/team-form no-mirror JSON now returns the view object with a note.
8. meta --sort contests without --pro is a usage error; BANS column only in pro mode.
9. Numeric team queries match ids only.
10. draft de-duplicates repeated enemies.
12. teams removed from default sync (pages through tens of thousands of rows).
Not fixed: 11 (pool unknown numeric id exits 0 with a note); validating would cost an extra call per run on a 2000/day budget.
