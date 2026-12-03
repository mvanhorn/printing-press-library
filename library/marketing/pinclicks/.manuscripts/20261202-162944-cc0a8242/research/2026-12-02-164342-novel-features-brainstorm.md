# Novel-features brainstorm (subagent output, first print)

## Customer model
**the operator — three-site operator (Site A, Example Account, Site C).** Today: tabs on /rankings, /accounts/<site>, Top Pins; rank tracker shows only current position; Pin Pro caps tracking at 25 keywords. Weekly ritual: check tracked keywords + account performance (newTop25/lostTop25/improved/declined), decide which keywords to push. Frustration: no "what changed since last week", and no visibility beyond the 25-keyword cap.

**pinterest-content-agent (sibling skill).** Today: no PinClicks access; the operator hand-copies keywords/annotations. Weekly ritual: per pin batch, study the top pins for a target keyword and mirror winning annotations. Frustration: annotations visible one pin at a time; no frequency across top 25 or across a board's keywords; can't audit an existing pin.

**pinterest-board-creation / ad-campaigns agents.** Today: keywords + volume pasted manually; picks by volume alone. Weekly ritual: shortlist keywords from a seed. Frustration: volume and competition on separate pages, one keyword at a time.

## Candidates (pre-cut)
C1 annotations top <kw...> — cross-keyword annotation frequency (a,c,e) · C2 annotations gap <pin-url> --keyword — missing winning annotations (a,b) · C3 rankings history — rank deltas from stored snapshots (a,c,e) · C4 pins presence --domain — your domains in any keyword's top pins (a,b) · C5 keywords opportunity — volume vs top-pin competition (a,c) · C6 accounts history — performance diffs (a,c) · C7 pins brief <kw> — mechanical profile of top 25 pins (b) · C8 keywords cluster (a) · C9 searches diff (c) · C10 links new (c) · C11 report weekly (a) · C12 keywords trend (c) · C13 pins history (c) · C14 keywords export-ads (a).
Inline checks: C8 fans out 20-50+ live calls; C11 scope creep; C14 wrapper; no LLM dependency anywhere.

## Survivors and kills
### Survivors
| # | Feature | Command | Score | Persona | Buildability | Proof |
|---|---|---|---|---|---|---|
| 1 | Cross-keyword annotation frequency | annotations top | 9/10 | content-agent | hand-code | stored top-pin snapshots; --refresh fan-out = #keywords |
| 2 | Domain presence in top pins | pins presence | 9/10 | the operator | hand-code | domain match over stored/live top pins; escapes tracking cap |
| 3 | Rank history and movers | rankings history | 8/10 | the operator | hand-code | local only, no live calls |
| 4 | Annotation gap for an existing pin | annotations gap | 8/10 | content-agent, the operator | hand-code | 1 Pin Stats call + stored frequencies |
| 5 | Keyword opportunity | keywords opportunity | 7/10 | board/ads agents | hand-code | 2 live calls per missing keyword, --max 10 |
| 6 | Account performance history | accounts history | 7/10 | the operator | hand-code | local snapshot diffs |
| 7 | Single-keyword pin brief | pins brief | 7/10 | content-agent | hand-code | ≤1 request |
### Killed candidates
| Feature | Kill reason | Closest survivor |
|---|---|---|
| keywords cluster | 20-50+ live calls per run; monthly use | keywords opportunity |
| searches diff | searches list already returns changes column | rankings history |
| links new | monthly at most | pins presence |
| report weekly | scope creep; composite of survivors | rankings history |
| keywords trend | metrics update rarely; flat series | keywords opportunity |
| pins history | occasional; per-pin fan-out | annotations gap |
| keywords export-ads | wrapper over keywords search --csv | keywords opportunity |
