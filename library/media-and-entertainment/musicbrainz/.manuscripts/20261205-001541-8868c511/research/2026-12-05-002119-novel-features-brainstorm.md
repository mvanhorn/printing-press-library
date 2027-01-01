# Novel features brainstorm (subagent output, first print)

## Customer model
- Priya, library tagger (Picard/beets): fixes wrong-edition matches weekly; frustration: release-group vs release split, long inc= strings for full tracklists with ISRCs.
- Dev, crate-digging DJ/collector: checks artist/label output, who produced/played, covers; frustration: discography filter not scriptable, personnel spread across recording/work/release rels.
- Sam, catalog data engineer: resolves ISRC/URL/fuzzy artist+title batches to MBIDs and builds crosswalks; frustration: per-identifier endpoints, hand-written throttles, re-implementing fuzzy match.
- Ava, answering agent: answers discography/members/producer/link questions; frustration: chained calls, guessed includes, IP throttling, release vs release-group confusion.

## Candidates (pre-cut)
discography, tracklist, credits, members, resolve, versions, label-catalog, xref, isrc-check, editions, new-since, timeline, tag-profile, disc-read, match, shared (16 candidates; sources a/b/c; rubric checks inline).

## Survivors and kills
### Survivors
discography 9/10, tracklist 9/10, credits 9/10, match 8/10, resolve 8/10, members 8/10, versions 7/10, xref 7/10. All hand-code. Long descriptions as recorded in the absorb manifest.

### Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| label-catalog | Thin wrapper over generated release list --label | discography |
| isrc-check | Duplicates resolve --stdin | resolve |
| editions | Same input surface as tracklist release-group mode | tracklist |
| new-since | Speculative demand, calls scale with artist list, hard to verify | discography |
| timeline | Merge of discography+members with no new data | members |
| tag-profile | Low evidence; per-release-group lookups break call budget | discography |
| disc-read | Needs libdiscid/optical drive; unverifiable | resolve |
| shared | Niche; graph version is scope creep at 1 req/s | credits |
