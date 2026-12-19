# Novel features brainstorm (subagent output, condensed audit trail)

## Customer model
- Maya, deal hunter and agent user: 15-25 wanted items on .com/.de; asks "is this a good price?"; distrusts "was" prices, guesses targets, burns free-plan requests blindly.
- Karim, Amazon reseller: ~60 ASINs on .com/.co.uk; weekly offer review; no diffs or local snapshots, pays credits to re-read offers.
- Lena, affiliate/deal editor: 10-20 "real deal" posts a week; bulk-adds 30-50 candidates, needs real drops sorted by %; re-adds by accident, no monthly cost preview.
- Tom, procurement buyer: ~20 SKUs daily; pauses/retargets one by one; can't state monthly burn, runway or interval what-if.

## Candidates (pre-cut)
C1 verdict, C2 drops, C3 watch add, C4 watch set, C5 budget, C6 offers diff, C7 compare (cross-marketplace), C8 wascheck, C9 restocks, C10 lows, C11 buybox, C12 target-suggest, C13 watch prune, C14 digest.

## Survivors (score DomainFit/Pain/Feasibility/Research)
1. verdict 10/10 (3/3/2/2) hand-code, data-source live
2. drops 10/10 (3/3/2/2) hand-code, local
3. watch add 9/10 (3/3/1/2) hand-code, live
4. budget 9/10 (3/2/2/2) hand-code, computed
5. watch set 7/10 (2/2/2/1) hand-code, live
6. offers diff 7/10 (2/2/1/2) hand-code, auto

## Killed
- C7 compare: up to 11 free-plan requests per call, needs FX service; use verdict --marketplace.
- C8 wascheck: folded into verdict --was. C9 restocks / C10 lows / C14 digest: filters/formatting of drops.
- C11 buybox: overlaps offers diff. C12 target-suggest: --target-rule on watch add/set.
- C13 watch prune: risky heuristic bulk DELETE; drops --broken + watch set --pause + budget --what-if-remove cover it.
