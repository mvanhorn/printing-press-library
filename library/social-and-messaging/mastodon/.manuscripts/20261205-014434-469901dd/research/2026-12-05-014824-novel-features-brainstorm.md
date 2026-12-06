# Novel features brainstorm (subagent audit trail, mastodon)
Personas: fediverse researcher (cross-instance trends, tag history), journalist (thread reconstruction, amplification, profile vetting), devrel community manager (multi-tag weekly pulse, co-occurrence, instance comparison), agent builder (low-noise multi-call answers under 300 req/5 min).
Candidates: C1 trends compare, C2 thread, C3 tags pulse, C4 profile, C5 instance compare, C6 tags cooccur, C7 spread, C8 trends drift, C9 overlap, C10 thread summarize, C11 cross-instance keyword search, C12 peers-diff, C13 tag languages, C14 edit detector, C15 directory find.
Survivors: C1 9/10, C2 9/10, C5 8/10, C3 8/10, C4 7/10, C6 7/10, C7 6/10 (all hand-code).
Killed: C8 (needs snapshot model; covered by tags pulse), C9 (rate limit, hidden follower lists), C10 (LLM dependency), C11 (auth gap; framework search reserved), C12 (niche), C13 (thin slice; in profile), C14 (niche), C15 (no server filter; rate limit).
