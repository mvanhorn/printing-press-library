# Novel features brainstorm (subagent output, first print)

## Customer model
1. Agent-in-the-loop: answers "is there an xkcd for this?" several times a week; frustration: hallucinated comic numbers/alt text, no search endpoint.
2. Community bot operator: posts new comics Mon/Wed/Fri, random on request, on-this-day throwbacks; frustration: hand-rolled state files, double posts, #404/interactive edge cases.
3. Long-time reader/writer: cites half-remembered comics in posts/PRs, browses years/today's date; frustration: broken refs, no citation format, no date browsing.
4. Data hobbyist/archivist: keeps a local metadata+image mirror; frustration: stale scripts with no incremental mode, no politeness, no manifest.

## Candidates (pre-cut)
C1 relevant, C2 cite, C3 fresh, C4 on-this-day, C5 published, C6 refs, C7 mirror, C8 quirks, C9 alt, C10 stats, C11 gaps, C12 explain, C13 post --webhook, C14 series, C15 title-diff.

## Survivors and kills
### Survivors
relevant 9/10, cite 8/10, fresh 8/10, on-this-day 7/10, published 7/10, refs 7/10, mirror 7/10 (all hand-code).
### Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| quirks | niche trivia; detection lives in mirror skip logic | mirror |
| alt | thin wrapper over comic get --select alt | cite |
| stats | duplicates analytics --group-by year | published |
| gaps | sync already fills gaps | refs |
| explain | external site, no leverage | cite |
| post --webhook | external service, posts to third parties | fresh |
| series | unverifiable grouping | relevant |
| title-diff | no persona ritual | published |
