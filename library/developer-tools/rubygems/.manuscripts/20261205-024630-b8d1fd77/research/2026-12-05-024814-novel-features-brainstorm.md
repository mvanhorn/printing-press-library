# Novel features brainstorm (subagent output, abridged audit trail)
Personas: Priya (Rails dependency upgrader), Marcus (supply-chain reviewer), Elena (maintainer of ~20 gems), agent answering gem-health questions.
Candidates (15): health, vet, compare, blast-radius, portfolio, cadence, adoption, lockfile check, owner-overlap, since, pulse, lookalikes, deps tree, attest-coverage, whois.
Survivors (6): health 8/10, compare 8/10, blast-radius 8/10, portfolio 7/10, adoption 7/10, lockfile check 8/10. All hand-code, all live (pp:data-source live).
Killed: vet (subset of health), cadence (fields in health), owner-overlap (4/10 niche), since (thin wrapper over versions list), pulse (group-by over versions timeframe), lookalikes (unbounded fan-out, 4/10), deps tree (cannot reproduce Bundler resolution), attest-coverage (health covers latest), whois (contained in portfolio).
