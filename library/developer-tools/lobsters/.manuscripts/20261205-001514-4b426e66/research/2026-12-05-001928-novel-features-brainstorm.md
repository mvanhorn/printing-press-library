# Novel features brainstorm (subagent a2620782521dd57c8 output, condensed verbatim tables)

## Customer model
1. Priya, backend dev and morning Lobsters reader. Today: browser front page, cannot tell what she saw yesterday, HTML-only search. Ritual: hottest daily, active twice a week, go/rust tags Fridays. Frustration: re-reading the same stories; no "new since last look".
2. Atlas, agent pipeline writing a daily tech digest. Today: hosted mcp-lobsters, raw flat comments with depth/parent_comment. Ritual: daily hottest+newest, top comments per story, pipe to summarizer. Frustration: bulky unstructured JSON, no dedupe across runs, no keyless typed binary.
3. Marco, OSS maintainer/blogger. Today: bookmarks for /t/go,rust, /domains/hisblog.dev, ~user pages. Ritual: weekly check whether his posts/repo were submitted. Frustration: interests scattered across feed types; no view of trending tags/domains.
4. Dana, community researcher. Today: one-off curl+jq on /~user.json and /~user/stories.json. Ritual: weekly profiles of users/tags. Frustration: hand-joining profile and submission data.

## Candidates (pre-cut)
C1 thread (keep), C2 unseen (keep), C3 radar (keep), C4 trends (keep), C5 dossier (keep), C6 rising (keep, snapshot table), C7 lineage, C8 controversial, C9 authored, C10 reading-list, C11 asks, C12 comments grep, C13 context, C14 domain-report.

## Survivors and kills
### Survivors
thread 9/10, unseen 9/10, radar 8/10, trends 8/10, dossier 7/10, rising 6/10 (all hand-code; see absorb manifest for How It Works, Evidence, Long Description).

### Killed candidates
| feature | kill reason | closest-surviving-sibling |
|---|---|---|
| Invite lineage | upward-only chain, speculative weekly use, 4/10 | dossier |
| Controversy ranker | public flags mostly 0, unverifiable, 4/10 | rising |
| Self-promo report | duplicates trends --authored-only | trends |
| Media-free reading list | thin filter; flag candidate | unseen |
| Ask/Show feed | endpoint rename of tags stories ask,show | radar |
| Comment search | reimplements framework search | thread |
| Story context pack | folded into thread --format markdown | thread |
| Domain report | overlaps trends --by domain and radar --domains | trends |
